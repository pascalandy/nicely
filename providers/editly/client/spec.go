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
		return nil, &InvalidSpecError{MsgKey: "spec_root_object", Reason: "editly spec root must be a JSON object"}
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
			return &InvalidSpecError{MsgKey: "spec_field_string", Field: "outPath", Reason: "spec outPath must be a non-empty string"}
		}
		spec.OutPath = outStr
	}
	if allowVal, found := root["allowRemoteRequests"]; found && allowVal != nil {
		allow, ok := allowVal.(bool)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_bool", Field: "allowRemoteRequests", Reason: "spec allowRemoteRequests must be a boolean"}
		}
		spec.AllowRemote = spec.AllowRemote || allow
	}
	if fastVal, found := root["fast"]; found && fastVal != nil {
		fast, ok := fastVal.(bool)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_bool", Field: "fast", Reason: "spec fast must be a boolean"}
		}
		spec.Fast = fast
	}
	for _, field := range []string{"loopAudio", "keepSourceAudio", "verbose", "enableFfmpegLog"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := val.(bool); !ok {
				return &InvalidSpecError{MsgKey: "spec_field_bool", Field: field, Reason: "spec " + field + " must be a boolean"}
			}
		}
	}
	for _, field := range []string{"width", "height", "fps"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := positiveNumber(val); !ok {
				return &InvalidSpecError{MsgKey: "spec_field_positive", Field: field, Reason: "spec " + field + " must be a positive number"}
			}
		}
	}
	if err := inspectVolumeField(root, "outputVolume"); err != nil {
		return err
	}
	for _, field := range []string{"clipsAudioVolume", "backgroundAudioVolume"} {
		if val, found := root[field]; found && val != nil {
			if _, ok := nonNegativeNumber(val); !ok {
				return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: field, Reason: "spec " + field + " must be a finite non-negative number"}
			}
		}
	}
	if err := inspectAudioNorm(root); err != nil {
		return err
	}
	if audioVal, found := root["audioFilePath"]; found && audioVal != nil {
		audioStr, ok := audioVal.(string)
		if !ok || audioStr == "" {
			return &InvalidSpecError{MsgKey: "spec_field_string", Field: "audioFilePath", Reason: "spec audioFilePath must be a non-empty string"}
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
			return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: field, Reason: "spec " + field + " must be a non-negative number"}
		}
	case string:
		if err := validateVolumeString(v, field); err != nil {
			return &InvalidSpecError{MsgKey: "spec_field_volume", Field: field, Reason: err.Error()}
		}
	default:
		return &InvalidSpecError{MsgKey: "spec_field_volume", Field: field, Reason: "spec " + field + " must be a number or volume string"}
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
		return &InvalidSpecError{MsgKey: "spec_field_object", Field: "audioNorm", Reason: "spec audioNorm must be an object"}
	}
	if enable, exists := obj["enable"]; exists && enable != nil {
		if _, ok := enable.(bool); !ok {
			return &InvalidSpecError{MsgKey: "spec_field_bool", Field: "audioNorm.enable", Reason: "spec audioNorm.enable must be a boolean"}
		}
	}
	for _, key := range []string{"gaussSize", "maxGain"} {
		if nVal, exists := obj[key]; exists && nVal != nil {
			if _, ok := positiveNumber(nVal); !ok {
				return &InvalidSpecError{MsgKey: "spec_field_positive", Field: "audioNorm." + key, Reason: "spec audioNorm." + key + " must be a positive number"}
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
		return nil, &InvalidSpecError{MsgKey: "spec_too_large", Reason: "editly spec exceeds maximum size of 4 MiB"}
	}
	return data, nil
}

func (s *InspectedSpec) addMediaPath(path string) {
	if IsHTTPURL(path) {
		s.RemoteInputs = append(s.RemoteInputs, path)
		return
	}
	s.LocalInputs = append(s.LocalInputs, path)
}
