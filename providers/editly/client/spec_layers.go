package client

import "maps"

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
		return &InvalidSpecError{MsgKey: "spec_clips_empty", Reason: "spec requires a non-empty clips array"}
	}
	clips, ok := clipsVal.([]any)
	if !ok || len(clips) == 0 {
		return &InvalidSpecError{MsgKey: "spec_clips_empty", Reason: "spec requires a non-empty clips array"}
	}
	for _, item := range clips {
		clip, ok := item.(map[string]any)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_object", Field: "clips[]", Reason: "each clip in spec must be an object"}
		}
		if dur, exists := clip["duration"]; exists && dur != nil {
			if _, ok := positiveNumber(dur); !ok {
				return &InvalidSpecError{MsgKey: "spec_field_positive", Field: "clip.duration", Reason: "clip duration must be a positive number"}
			}
		}
		if err := inspectTransitionObj(clip["transition"]); err != nil {
			return err
		}
		layersVal, exists := clip["layers"]
		if !exists || layersVal == nil {
			return &InvalidSpecError{MsgKey: "spec_clip_layers_empty", Reason: "each clip requires one or more layers"}
		}
		var layers []any
		switch v := layersVal.(type) {
		case []any:
			layers = v
		case map[string]any:
			layers = []any{v}
		default:
			return &InvalidSpecError{MsgKey: "spec_clip_layers_type", Reason: "clip layers must be an object or array of objects"}
		}
		if len(layers) == 0 {
			return &InvalidSpecError{MsgKey: "spec_clip_layers_empty", Reason: "each clip requires one or more layers"}
		}
		for _, layerItem := range layers {
			layer, ok := layerItem.(map[string]any)
			if !ok {
				return &InvalidSpecError{MsgKey: "spec_field_object", Field: "layers[]", Reason: "each layer must be an object"}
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
		return &InvalidSpecError{MsgKey: "spec_func_unsupported", Reason: "custom JavaScript func layers are not supported via CLI JSON5 specs", HintKey: "spec_func"}
	}
	layerType, ok := layerIn["type"].(string)
	if !ok || layerType == "" {
		return &InvalidSpecError{MsgKey: "spec_layer_type_empty", Reason: "every layer must declare a non-empty string type"}
	}
	if layerType == "canvas" || layerType == "fabric" {
		return &InvalidSpecError{MsgKey: "spec_canvas_unsupported", Reason: "canvas and fabric layers require JavaScript functions unsupported via CLI JSON5", HintKey: "spec_func"}
	}
	if !allowedLayerTypes[layerType] {
		return &InvalidSpecError{MsgKey: "spec_layer_type_unsupported", Layer: layerType, Reason: "unsupported editly layer type " + layerType}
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
			return &InvalidSpecError{MsgKey: "spec_layer_field_required", Layer: layerType, Field: "path", Reason: layerType + " layer requires a non-empty path"}
		}
		spec.addMediaPath(pathStr)
	}
	if textRequiredLayers[layerType] {
		textStr, ok := layer["text"].(string)
		if !ok || textStr == "" {
			return &InvalidSpecError{MsgKey: "spec_layer_field_required", Layer: layerType, Field: "text", Reason: layerType + " layer requires a non-empty text"}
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
	if err := inspectMixVolume(layer); err != nil {
		return err
	}
	if layerType == "audio" || layerType == "detached-audio" {
		if err := inspectTrackLoop(layer); err != nil {
			return err
		}
	}
	return inspectCutAndStart(layer)
}

func inspectGLLayer(layer map[string]any, spec *InspectedSpec) error {
	fragPath, ok := layer["fragmentPath"].(string)
	if !ok || fragPath == "" {
		return &InvalidSpecError{MsgKey: "spec_layer_field_required", Layer: "gl", Field: "fragmentPath", Reason: "gl layer requires a non-empty local fragmentPath"}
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
			return &InvalidSpecError{MsgKey: "spec_local_path", Field: "gl." + key, Reason: "gl " + key + " must be a non-empty path"}
		}
		if IsHTTPURL(str) {
			return &InvalidSpecError{MsgKey: "spec_local_path", Field: "gl." + key, Reason: "gl " + key + " must be a local file path"}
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
		return &InvalidSpecError{MsgKey: "spec_local_path", Field: "fontPath", Reason: "fontPath must be a non-empty local file path"}
	}
	if IsHTTPURL(fontStr) {
		return &InvalidSpecError{MsgKey: "spec_local_path", Field: "fontPath", Reason: "fontPath must be a local file path"}
	}
	spec.LocalInputs = append(spec.LocalInputs, fontStr)
	return nil
}
