package client

func inspectDefaults(root map[string]any, spec *InspectedSpec, opts CommonOpts) error {
	val, found := root["defaults"]
	if !found {
		return nil
	}
	defs, ok := val.(map[string]any)
	if !ok {
		return &InvalidSpecError{MsgKey: "spec_field_object", Field: "defaults", Reason: "spec defaults must be an object"}
	}
	if dur, exists := defs["duration"]; exists {
		if dur == nil {
			if opts.ClipDuration == nil {
				return &InvalidSpecError{MsgKey: "spec_field_positive", Field: "defaults.duration", Reason: "spec defaults.duration must be a positive number"}
			}
		} else if _, ok := positiveNumber(dur); !ok {
			return &InvalidSpecError{MsgKey: "spec_field_positive", Field: "defaults.duration", Reason: "spec defaults.duration must be a positive number"}
		}
	}
	if err := inspectDefaultsTransition(defs["transition"], opts); err != nil {
		return err
	}
	if layerVal, exists := defs["layer"]; exists && layerVal != nil {
		layerMap, ok := layerVal.(map[string]any)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_object", Field: "defaults.layer", Reason: "spec defaults.layer must be an object"}
		}
		spec.defaultLayer = layerMap
		if err := inspectDefaultLayerFields(layerMap, spec); err != nil {
			return err
		}
	}
	if ltVal, exists := defs["layerType"]; exists && ltVal != nil {
		ltMap, ok := ltVal.(map[string]any)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_object", Field: "defaults.layerType", Reason: "spec defaults.layerType must be an object"}
		}
		for layerType, entry := range ltMap {
			entryMap, ok := entry.(map[string]any)
			if !ok {
				return &InvalidSpecError{MsgKey: "spec_layer_type_entry_object", Reason: "spec defaults.layerType entries must be objects"}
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
		return &InvalidSpecError{MsgKey: "spec_func_unsupported", Reason: "custom JavaScript func layers are not supported via CLI JSON5 specs", HintKey: "spec_func"}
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
			return &InvalidSpecError{MsgKey: "spec_field_string", Field: "defaults.layer.path", Reason: "default layer path must be a non-empty string"}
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
		return &InvalidSpecError{MsgKey: "spec_field_array", Field: "audioTracks", Reason: "spec audioTracks must be an array"}
	}
	for _, item := range tracks {
		track, ok := item.(map[string]any)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_object", Field: "audioTracks[]", Reason: "each audioTrack must be an object"}
		}
		pathStr, ok := track["path"].(string)
		if !ok || pathStr == "" {
			return &InvalidSpecError{MsgKey: "spec_field_string", Field: "audioTracks[].path", Reason: "each audioTrack requires a non-empty path"}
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
