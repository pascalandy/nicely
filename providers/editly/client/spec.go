package client

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"strconv"
)

const maxSpecBytes = 4 << 20

// InspectedSpec holds validated JSON5 edit spec fields and referenced paths.
type InspectedSpec struct {
	Root          map[string]any
	OutPath       string
	AllowRemote   bool
	Fast          bool
	LocalInputs   []string
	RemoteInputs  []string
	defaultLayer  map[string]any
	defaultByType map[string]map[string]any
}

// InspectSpec parses and validates an editly JSON or JSON5 edit spec file.
func InspectSpec(path string, cliAllowRemote bool, cliOut string, cliOpts ...CommonOpts) (*InspectedSpec, error) {
	var opts CommonOpts
	if len(cliOpts) > 0 {
		opts = cliOpts[0]
	}
	if err := ValidateInputFile(path, "spec"); err != nil {
		return nil, err
	}
	raw, err := readSpecFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := ParseJSON5(raw)
	if err != nil {
		return nil, err
	}
	root, ok := parsed.(map[string]any)
	if !ok {
		return nil, &InvalidSpecError{Reason: "editly spec root must be a JSON object"}
	}
	spec := &InspectedSpec{
		Root:          root,
		OutPath:       DefaultOutputPath,
		AllowRemote:   cliAllowRemote,
		defaultByType: map[string]map[string]any{},
	}
	if err := inspectTopLevel(root, spec); err != nil {
		return nil, err
	}
	if cliOut != "" {
		spec.OutPath = cliOut
	}
	if err := inspectDefaults(root, spec, opts); err != nil {
		return nil, err
	}
	if err := inspectAudioTracks(root, spec); err != nil {
		return nil, err
	}
	if err := inspectClips(root, spec); err != nil {
		return nil, err
	}
	for _, remote := range spec.RemoteInputs {
		if !spec.AllowRemote {
			return nil, &RemoteRequestsDeniedError{Target: remote, Reason: "remote media URL requires --allow-remote-requests"}
		}
	}
	return spec, nil
}

func inspectTopLevel(root map[string]any, spec *InspectedSpec) error {
	for _, forbidden := range []string{"ffmpegPath", "ffprobePath"} {
		if _, found := root[forbidden]; found {
			return &UsageError{Name: "spec", HintKey: "spec_forbidden_bin", Reason: forbidden + " is not allowed in an editly spec"}
		}
	}
	if _, found := root["customOutputArgs"]; found {
		return &UsageError{Name: "spec", HintKey: "spec_forbidden_args", Reason: "customOutputArgs is not allowed in an editly spec"}
	}
	if keepTmp, found := root["keepTmp"]; found {
		val, ok := keepTmp.(bool)
		if !ok || val {
			return &UsageError{Name: "spec", HintKey: "spec_keep_tmp", Reason: "keepTmp cannot be enabled in an editly spec"}
		}
	}
	if outVal, found := root["outPath"]; found && outVal != nil {
		outStr, ok := outVal.(string)
		if !ok || outStr == "" {
			return &InvalidSpecError{Reason: "spec outPath must be a non-empty string"}
		}
		spec.OutPath = outStr
	}
	if allowVal, found := root["allowRemoteRequests"]; found && allowVal != nil {
		allow, ok := allowVal.(bool)
		if !ok {
			return &InvalidSpecError{Reason: "spec allowRemoteRequests must be a boolean"}
		}
		spec.AllowRemote = spec.AllowRemote || allow
	}
	if fastVal, found := root["fast"]; found && fastVal != nil {
		fast, ok := fastVal.(bool)
		if !ok {
			return &InvalidSpecError{Reason: "spec fast must be a boolean"}
		}
		spec.Fast = fast
	}
	for _, field := range []string{"loopAudio", "keepSourceAudio", "verbose", "enableFfmpegLog"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := val.(bool); !ok {
				return &InvalidSpecError{Reason: "spec " + field + " must be a boolean"}
			}
		}
	}
	for _, field := range []string{"width", "height", "fps"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := positiveNumber(val); !ok {
				return &InvalidSpecError{Reason: "spec " + field + " must be a positive number"}
			}
		}
	}
	if err := inspectVolumeField(root, "outputVolume"); err != nil {
		return err
	}
	for _, field := range []string{"clipsAudioVolume", "backgroundAudioVolume"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := nonNegativeNumber(val); !ok {
				return &InvalidSpecError{Reason: "spec " + field + " must be a finite non-negative number"}
			}
		}
	}
	if err := inspectAudioNorm(root); err != nil {
		return err
	}
	if audioVal, found := root["audioFilePath"]; found && audioVal != nil {
		audioStr, ok := audioVal.(string)
		if !ok || audioStr == "" {
			return &InvalidSpecError{Reason: "spec audioFilePath must be a non-empty string"}
		}
		spec.addMediaPath(audioStr)
	}
	return nil
}

func inspectVolumeField(root map[string]any, field string) error {
	val, found := root[field]
	if !found || val == nil {
		return nil
	}
	switch v := val.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(v.String(), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return &InvalidSpecError{Reason: "spec " + field + " must be a non-negative number"}
		}
	case string:
		if err := validateVolumeString(v, field); err != nil {
			return &InvalidSpecError{Reason: err.Error()}
		}
	default:
		return &InvalidSpecError{Reason: "spec " + field + " must be a number or volume string"}
	}
	return nil
}

func inspectAudioNorm(root map[string]any) error {
	val, found := root["audioNorm"]
	if !found || val == nil {
		return nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return &InvalidSpecError{Reason: "spec audioNorm must be an object"}
	}
	if enable, exists := obj["enable"]; exists && enable != nil {
		if _, ok := enable.(bool); !ok {
			return &InvalidSpecError{Reason: "spec audioNorm.enable must be a boolean"}
		}
	}
	for _, key := range []string{"gaussSize", "maxGain"} {
		if nVal, exists := obj[key]; exists && nVal != nil {
			if _, ok := positiveNumber(nVal); !ok {
				return &InvalidSpecError{Reason: "spec audioNorm." + key + " must be a positive number"}
			}
		}
	}
	return nil
}

func readSpecFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, inputFileError(path, "spec", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxSpecBytes+1))
	if err != nil {
		return nil, inputFileError(path, "spec", err)
	}
	if len(data) > maxSpecBytes {
		return nil, &InvalidSpecError{Reason: "editly spec exceeds maximum size of 4 MiB"}
	}
	return data, nil
}

func inspectDefaults(root map[string]any, spec *InspectedSpec, opts CommonOpts) error {
	val, found := root["defaults"]
	if !found {
		return nil
	}
	defs, ok := val.(map[string]any)
	if !ok {
		return &InvalidSpecError{Reason: "spec defaults must be an object"}
	}
	if dur, exists := defs["duration"]; exists {
		if dur == nil {
			if opts.ClipDuration == nil {
				return &InvalidSpecError{Reason: "spec defaults.duration must be a positive number"}
			}
		} else if _, ok := positiveNumber(dur); !ok {
			return &InvalidSpecError{Reason: "spec defaults.duration must be a positive number"}
		}
	}
	if err := inspectDefaultsTransition(defs["transition"], opts); err != nil {
		return err
	}
	if layerVal, exists := defs["layer"]; exists && layerVal != nil {
		layerMap, ok := layerVal.(map[string]any)
		if !ok {
			return &InvalidSpecError{Reason: "spec defaults.layer must be an object"}
		}
		spec.defaultLayer = layerMap
		if err := inspectDefaultLayerFields(layerMap, spec); err != nil {
			return err
		}
	}
	if ltVal, exists := defs["layerType"]; exists && ltVal != nil {
		ltMap, ok := ltVal.(map[string]any)
		if !ok {
			return &InvalidSpecError{Reason: "spec defaults.layerType must be an object"}
		}
		for layerType, entry := range ltMap {
			entryMap, ok := entry.(map[string]any)
			if !ok {
				return &InvalidSpecError{Reason: "spec defaults.layerType entries must be objects"}
			}
			spec.defaultByType[layerType] = entryMap
			if err := inspectDefaultLayerFields(entryMap, spec); err != nil {
				return err
			}
		}
	}
	return nil
}

func inspectDefaultLayerFields(obj map[string]any, spec *InspectedSpec) error {
	if _, hasFunc := obj["func"]; hasFunc {
		return &InvalidSpecError{Reason: "custom JavaScript func layers are not supported via CLI JSON5 specs", HintKey: "spec_func"}
	}
	if err := inspectOptionalFont(obj, spec); err != nil {
		return err
	}
	if err := inspectMixVolume(obj); err != nil {
		return err
	}
	if pathVal, exists := obj["path"]; exists && pathVal != nil {
		pathStr, ok := pathVal.(string)
		if !ok || pathStr == "" {
			return &InvalidSpecError{Reason: "default layer path must be a non-empty string"}
		}
		spec.addMediaPath(pathStr)
	}
	return inspectOptionalGLPaths(obj, spec)
}

func inspectAudioTracks(root map[string]any, spec *InspectedSpec) error {
	val, found := root["audioTracks"]
	if !found {
		return nil
	}
	tracks, ok := val.([]any)
	if !ok {
		return &InvalidSpecError{Reason: "spec audioTracks must be an array"}
	}
	for _, item := range tracks {
		track, ok := item.(map[string]any)
		if !ok {
			return &InvalidSpecError{Reason: "each audioTrack must be an object"}
		}
		pathStr, ok := track["path"].(string)
		if !ok || pathStr == "" {
			return &InvalidSpecError{Reason: "each audioTrack requires a non-empty path"}
		}
		spec.addMediaPath(pathStr)
		if err := inspectMixVolume(track); err != nil {
			return err
		}
		if err := inspectTrackLoop(track); err != nil {
			return err
		}
		if err := inspectCutAndStart(track); err != nil {
			return err
		}
	}
	return nil
}

func (s *InspectedSpec) addMediaPath(path string) {
	if IsHTTPURL(path) {
		s.RemoteInputs = append(s.RemoteInputs, path)
		return
	}
	s.LocalInputs = append(s.LocalInputs, path)
}
