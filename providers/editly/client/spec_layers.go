package client

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"strconv"
)

var allowedLayerTypes = map[string]bool{
	"video":            true,
	"audio":            true,
	"detached-audio":   true,
	"image":            true,
	"image-overlay":    true,
	"title":            true,
	"subtitle":         true,
	"title-background": true,
	"news-title":       true,
	"slide-in-text":    true,
	"fill-color":       true,
	"pause":            true,
	"radial-gradient":  true,
	"linear-gradient":  true,
	"rainbow-colors":   true,
	"gl":               true,
	"editly-banner":    true,
}

var pathRequiredLayers = map[string]bool{
	"video":          true,
	"audio":          true,
	"detached-audio": true,
	"image":          true,
	"image-overlay":  true,
}

var textRequiredLayers = map[string]bool{
	"title":            true,
	"subtitle":         true,
	"title-background": true,
	"news-title":       true,
	"slide-in-text":    true,
}

func inspectClips(root map[string]any, spec *InspectedSpec) error {
	clipsVal, found := root["clips"]
	if !found || clipsVal == nil {
		return &InvalidSpecError{Reason: "spec requires a non-empty clips array"}
	}
	clips, ok := clipsVal.([]any)
	if !ok || len(clips) == 0 {
		return &InvalidSpecError{Reason: "spec requires a non-empty clips array"}
	}
	for _, item := range clips {
		clip, ok := item.(map[string]any)
		if !ok {
			return &InvalidSpecError{Reason: "each clip in spec must be an object"}
		}
		if dur, exists := clip["duration"]; exists && dur != nil {
			if _, ok := positiveNumber(dur); !ok {
				return &InvalidSpecError{Reason: "clip duration must be a positive number"}
			}
		}
		if err := inspectTransitionObj(clip["transition"]); err != nil {
			return err
		}
		layersVal, exists := clip["layers"]
		if !exists || layersVal == nil {
			return &InvalidSpecError{Reason: "each clip requires one or more layers"}
		}
		var layers []any
		switch v := layersVal.(type) {
		case []any:
			layers = v
		case map[string]any:
			layers = []any{v}
		default:
			return &InvalidSpecError{Reason: "clip layers must be an object or array of objects"}
		}
		if len(layers) == 0 {
			return &InvalidSpecError{Reason: "each clip requires one or more layers"}
		}
		for _, layerItem := range layers {
			layer, ok := layerItem.(map[string]any)
			if !ok {
				return &InvalidSpecError{Reason: "each layer must be an object"}
			}
			if err := inspectLayer(layer, spec); err != nil {
				return err
			}
		}
	}
	return nil
}

func inspectLayer(layerIn map[string]any, spec *InspectedSpec) error {
	if _, hasFunc := layerIn["func"]; hasFunc {
		return &InvalidSpecError{Reason: "custom JavaScript func layers are not supported via CLI JSON5 specs", HintKey: "spec_func"}
	}
	layerType, ok := layerIn["type"].(string)
	if !ok || layerType == "" {
		return &InvalidSpecError{Reason: "every layer must declare a non-empty string type"}
	}
	if layerType == "canvas" || layerType == "fabric" {
		return &InvalidSpecError{Reason: "canvas and fabric layers require JavaScript functions unsupported via CLI JSON5", HintKey: "spec_func"}
	}
	if !allowedLayerTypes[layerType] {
		return &InvalidSpecError{Reason: "unsupported editly layer type " + layerType}
	}
	// Merge defaults.layer, defaults.layerType[type], and layerIn like parseConfig.js:137.
	layer := make(map[string]any, len(layerIn)+len(spec.defaultLayer))
	maps.Copy(layer, spec.defaultLayer)
	if typeDefs, found := spec.defaultByType[layerType]; found {
		maps.Copy(layer, typeDefs)
	}
	maps.Copy(layer, layerIn)
	if pathRequiredLayers[layerType] {
		pathStr, ok := layer["path"].(string)
		if !ok || pathStr == "" {
			return &InvalidSpecError{Reason: layerType + " layer requires a non-empty path"}
		}
		spec.addMediaPath(pathStr)
	}
	if textRequiredLayers[layerType] {
		textStr, ok := layer["text"].(string)
		if !ok || textStr == "" {
			return &InvalidSpecError{Reason: layerType + " layer requires a non-empty text"}
		}
	}
	if layerType == "gl" {
		if err := inspectGLLayer(layer, spec); err != nil {
			return err
		}
	}
	if err := inspectOptionalFont(layer, spec); err != nil {
		return err
	}
	return inspectCutAndStart(layer)
}

func inspectGLLayer(layer map[string]any, spec *InspectedSpec) error {
	fragPath, _ := layer["fragmentPath"].(string)
	fragSrc, _ := layer["fragmentSrc"].(string)
	if fragPath == "" && fragSrc == "" {
		return &InvalidSpecError{Reason: "gl layer requires fragmentPath or fragmentSrc"}
	}
	return inspectOptionalGLPaths(layer, spec)
}

func inspectOptionalGLPaths(layer map[string]any, spec *InspectedSpec) error {
	for _, key := range []string{"fragmentPath", "vertexPath"} {
		val, exists := layer[key]
		if !exists || val == nil {
			continue
		}
		str, ok := val.(string)
		if !ok || str == "" {
			return &InvalidSpecError{Reason: "gl " + key + " must be a non-empty path"}
		}
		if IsHTTPURL(str) {
			return &InvalidSpecError{Reason: "gl " + key + " must be a local file path"}
		}
		spec.LocalInputs = append(spec.LocalInputs, str)
	}
	return nil
}

func inspectOptionalFont(obj map[string]any, spec *InspectedSpec) error {
	val, exists := obj["fontPath"]
	if !exists || val == nil {
		return nil
	}
	fontStr, ok := val.(string)
	if !ok || fontStr == "" {
		return &InvalidSpecError{Reason: "fontPath must be a non-empty local file path"}
	}
	if IsHTTPURL(fontStr) {
		return &InvalidSpecError{Reason: "fontPath must be a local file path"}
	}
	spec.LocalInputs = append(spec.LocalInputs, fontStr)
	return nil
}

func inspectTransitionObj(val any) error {
	if val == nil {
		return nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return &InvalidSpecError{Reason: "transition must be an object or null"}
	}
	if dur, exists := obj["duration"]; exists && dur != nil {
		if _, ok := nonNegativeNumber(dur); !ok {
			return &InvalidSpecError{Reason: "transition duration must be a non-negative number"}
		}
	}
	for _, curve := range []string{"audioOutCurve", "audioInCurve"} {
		if cVal, exists := obj[curve]; exists && cVal != nil {
			str, ok := cVal.(string)
			if !ok || !isSimpleIdentifier(str) {
				return &InvalidSpecError{Reason: "transition " + curve + " must be a simple curve name"}
			}
		}
	}
	return nil
}

func inspectCutAndStart(obj map[string]any) error {
	var cutFrom, cutTo float64
	hasFrom, hasTo := false, false
	if val, exists := obj["cutFrom"]; exists && val != nil {
		n, ok := nonNegativeNumber(val)
		if !ok {
			return &InvalidSpecError{Reason: "cutFrom must be a non-negative number"}
		}
		cutFrom, hasFrom = n, true
	}
	if val, exists := obj["cutTo"]; exists && val != nil {
		n, ok := nonNegativeNumber(val)
		if !ok {
			return &InvalidSpecError{Reason: "cutTo must be a non-negative number"}
		}
		cutTo, hasTo = n, true
	}
	if hasFrom && hasTo && cutTo <= cutFrom {
		return &InvalidSpecError{Reason: "cutFrom must be lower than cutTo"}
	}
	if val, exists := obj["start"]; exists && val != nil {
		if _, ok := nonNegativeNumber(val); !ok {
			return &InvalidSpecError{Reason: "start must be a non-negative number"}
		}
	}
	return nil
}

func isSimpleIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		b := value[i]
		isAlphaNum := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
		if !isAlphaNum && b != '-' && b != '_' {
			return false
		}
	}
	return true
}

// WriteStagedSpec writes a JSON copy pinned to stagedOutput and initialized defaults.
func (s *InspectedSpec) WriteStagedSpec(stagedOutput string, ensureDefaults bool) (string, error) {
	cloned := maps.Clone(s.Root)
	cloned["outPath"] = stagedOutput
	if ensureDefaults {
		if _, ok := cloned["defaults"].(map[string]any); !ok {
			cloned["defaults"] = map[string]any{}
		}
	}
	encoded, err := json.Marshal(cloned)
	if err != nil {
		return "", &RuntimeError{Reason: "could not serialize staged editly spec"}
	}
	file, err := os.CreateTemp("", "ncly-editly-spec-*.json")
	if err != nil {
		return "", &RuntimeError{Reason: "could not create staged editly spec"}
	}
	name := file.Name()
	if _, err := file.Write(encoded); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", &RuntimeError{Reason: "could not write staged editly spec"}
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", &RuntimeError{Reason: "could not close staged editly spec"}
	}
	return name, nil
}

func positiveNumber(val any) (float64, bool) {
	n, ok := nonNegativeNumber(val)
	return n, ok && n > 0
}

func nonNegativeNumber(val any) (float64, bool) {
	num, ok := val.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(num.String(), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, false
	}
	return f, true
}
