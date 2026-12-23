package client

import "errors"

func inspectDefaultsTransition(val any, opts CommonOpts) error {
	if err := inspectTransitionObj(val); err != nil {
		return err
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return nil
	}
	nameVal, exists := obj["name"]
	if !exists || nameVal != nil || opts.TransitionName != "" {
		return nil
	}
	if opts.TransitionDuration != nil {
		if *opts.TransitionDuration == 0 {
			return nil
		}
		return &InvalidSpecError{MsgKey: "spec_field_string", Field: "defaults.transition.name", Reason: "spec defaults.transition.name must be a non-empty string"}
	}
	if dur, hasDur := obj["duration"]; hasDur && dur != nil {
		if n, ok := nonNegativeNumber(dur); ok && n == 0 {
			return nil
		}
	}
	return &InvalidSpecError{MsgKey: "spec_field_string", Field: "defaults.transition.name", Reason: "spec defaults.transition.name must be a non-empty string"}
}

func inspectTransitionObj(val any) error {
	if val == nil {
		return nil
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return &InvalidSpecError{MsgKey: "spec_field_object", Field: "transition", Reason: "transition must be an object or null"}
	}
	if nameVal, exists := obj["name"]; exists && nameVal != nil {
		nameStr, ok := nameVal.(string)
		if !ok || nameStr == "" {
			return &InvalidSpecError{MsgKey: "spec_field_string", Field: "transition.name", Reason: "transition name must be a non-empty string"}
		}
		if err := ValidateTransitionName(nameStr); err != nil {
			var usage *UsageError
			if errors.As(err, &usage) {
				return &InvalidSpecError{MsgKey: "spec_transition_name_invalid", Reason: usage.Reason}
			}
			return err
		}
	}
	if dur, exists := obj["duration"]; exists && dur != nil {
		if _, ok := nonNegativeNumber(dur); !ok {
			return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: "transition.duration", Reason: "transition duration must be a non-negative number"}
		}
	}
	if easeVal, exists := obj["easing"]; exists && easeVal != nil {
		easeStr, ok := easeVal.(string)
		if !ok || (easeStr != "" && easeStr != "easeOutExpo") {
			return &InvalidSpecError{MsgKey: "spec_transition_easing", Reason: "transition easing must be null or easeOutExpo"}
		}
	}
	for _, curve := range []string{"audioOutCurve", "audioInCurve"} {
		if cVal, exists := obj[curve]; exists && cVal != nil {
			str, ok := cVal.(string)
			if !ok || !isSimpleIdentifier(str) {
				return &InvalidSpecError{MsgKey: "spec_transition_curve", Field: curve, Reason: "transition " + curve + " must be a simple curve name"}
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
			return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: "cutFrom", Reason: "cutFrom must be a non-negative number"}
		}
		cutFrom, hasFrom = n, true
	}
	if val, exists := obj["cutTo"]; exists && val != nil {
		n, ok := nonNegativeNumber(val)
		if !ok {
			return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: "cutTo", Reason: "cutTo must be a non-negative number"}
		}
		cutTo, hasTo = n, true
	}
	if hasFrom && hasTo && cutTo <= cutFrom {
		return &InvalidSpecError{MsgKey: "spec_cut_order", Reason: "cutFrom must be lower than cutTo"}
	}
	if val, exists := obj["start"]; exists && val != nil {
		if _, ok := nonNegativeNumber(val); !ok {
			return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: "start", Reason: "start must be a non-negative number"}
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
