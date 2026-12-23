package client

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"strconv"
)

// WriteStagedSpec writes a JSON copy pinned to stagedOutput and merges CLI default overrides.
func (s *InspectedSpec) WriteStagedSpec(stagedOutput string, opts CommonOpts) (string, error) {
	cloned := maps.Clone(s.Root)
	cloned["outPath"] = stagedOutput
	mergeSpecDefaults(cloned, opts)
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

func inspectMixVolume(obj map[string]any) error {
	val, exists := obj["mixVolume"]
	if !exists || val == nil {
		return nil
	}
	if _, ok := nonNegativeNumber(val); !ok {
		return &InvalidSpecError{MsgKey: "spec_field_non_negative", Field: "mixVolume", Reason: "mixVolume must be a finite non-negative number"}
	}
	return nil
}

func inspectTrackLoop(obj map[string]any) error {
	val, exists := obj["loop"]
	if !exists || val == nil {
		return nil
	}
	if b, ok := val.(bool); ok {
		if b {
			return &InvalidSpecError{MsgKey: "spec_track_loop", Reason: "loop must be false or an integer >= -1"}
		}
		return nil
	}
	num, ok := val.(json.Number)
	if !ok {
		return &InvalidSpecError{MsgKey: "spec_track_loop", Reason: "loop must be false or an integer >= -1"}
	}
	n, err := strconv.ParseInt(num.String(), 10, 64)
	if err != nil || n < -1 {
		return &InvalidSpecError{MsgKey: "spec_track_loop", Reason: "loop must be false or an integer >= -1"}
	}
	return nil
}

func mergeSpecDefaults(cloned map[string]any, opts CommonOpts) {
	if !opts.needsSpecDefaults() {
		return
	}
	defs := map[string]any{}
	if existing, ok := cloned["defaults"].(map[string]any); ok {
		maps.Copy(defs, existing)
	}
	if opts.ClipDuration != nil {
		defs["duration"] = *opts.ClipDuration
	}
	if opts.TransitionName != "" || opts.TransitionDuration != nil {
		tr := map[string]any{}
		if existing, ok := defs["transition"].(map[string]any); ok {
			maps.Copy(tr, existing)
		}
		if opts.TransitionName != "" {
			tr["name"] = opts.TransitionName
		}
		if opts.TransitionDuration != nil {
			tr["duration"] = *opts.TransitionDuration
		}
		defs["transition"] = tr
	}
	if opts.FontPath != "" {
		layer := map[string]any{}
		if existing, ok := defs["layer"].(map[string]any); ok {
			maps.Copy(layer, existing)
		}
		layer["fontPath"] = opts.FontPath
		defs["layer"] = layer
	}
	cloned["defaults"] = defs
}
