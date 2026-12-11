package client

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

var (
	namedFrameRates = []string{"ntsc", "film", "pal", "ntsc_film"}
	markerColors    = []string{"blue", "red", "orange", "yellow", "green", "cyan", "purple", "pink", "white"}
)

func checkNoOptionPrefixes(pairs [][2]string) error {
	for _, pair := range pairs {
		if err := rejectOptionPrefix(pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

func rejectOptionPrefix(name, value string) error {
	if _, isOpt := strings.CutPrefix(value, "--"); isOpt {
		return &UsageError{Name: name, HintKey: "option_prefix", Reason: name + " cannot start with '--'"}
	}
	return nil
}

func validateLevelSpec(name, spec string) (int, string, error) {
	if err := rejectOptionPrefix(name, spec); err != nil {
		return 0, "", err
	}
	lvlStr, val, ok := strings.Cut(spec, ":")
	if !ok || strings.TrimSpace(val) == "" {
		return 0, "", &UsageError{Name: name, HintKey: "level_spec", Reason: name + " must use LEVEL:VALUE"}
	}
	lvl, err := strconv.Atoi(strings.TrimSpace(lvlStr))
	if err != nil || lvl < 2 {
		return 0, "", &UsageError{Name: name, HintKey: "level_spec", Reason: name + " level must be an integer >= 2"}
	}
	if err := rejectOptionPrefix(name, val); err != nil {
		return 0, "", err
	}
	return lvl, val, nil
}

func validateFrameRate(value string) error {
	if slices.Contains(namedFrameRates, value) {
		return nil
	}
	return validatePositiveRational("frame-rate", "frame_rate", value)
}

func validateSampleRate(value string) error {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return &UsageError{Name: "sample-rate", HintKey: "sample_rate", Reason: "sample-rate must not be empty"}
	}
	mult := 1.0
	if numStr, ok := strings.CutSuffix(raw, "kHz"); ok {
		mult = 1000.0
		raw = strings.TrimSpace(numStr)
	} else if numStr, ok := strings.CutSuffix(raw, "Hz"); ok {
		raw = strings.TrimSpace(numStr)
	}
	n, err := strconv.ParseFloat(raw, 64)
	if !isPlainDecimal(raw) || err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return &UsageError{Name: "sample-rate", HintKey: "sample_rate", Reason: "sample-rate must be a decimal number with optional Hz or kHz"}
	}
	hz := n * mult
	if hz < 100 || hz > 768000 {
		return &UsageError{Name: "sample-rate", HintKey: "sample_rate", Reason: "sample-rate must be between 100 and 768000 Hz"}
	}
	return nil
}

func isPlainDecimal(s string) bool {
	if s == "" {
		return false
	}
	digits := 0
	dots := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits++
		} else if c == '.' {
			dots++
			if dots > 1 {
				return false
			}
		} else {
			return false
		}
	}
	return digits > 0
}

func validateMarker(spec string) error {
	if err := rejectOptionPrefix("marker", spec); err != nil {
		return err
	}
	parts := strings.SplitN(spec, ",", 4)
	if strings.TrimSpace(parts[0]) == "" {
		return &UsageError{Name: "marker", HintKey: "marker", Reason: "marker time must not be empty"}
	}
	if len(parts) >= 3 {
		if color := strings.TrimSpace(parts[2]); color != "" && !slices.Contains(markerColors, strings.ToLower(color)) {
			return &UsageError{Name: "marker", HintKey: "marker", Reason: "unknown marker color: " + color}
		}
	}
	return nil
}

func validateResolution(value string) error {
	wStr, hStr, ok := strings.Cut(value, ",")
	if !ok {
		return &UsageError{Name: "resolution", HintKey: "resolution", Reason: "resolution must be WIDTH,HEIGHT"}
	}
	w, wErr := strconv.Atoi(strings.TrimSpace(wStr))
	h, hErr := strconv.Atoi(strings.TrimSpace(hStr))
	if wErr != nil || hErr != nil || w <= 0 || h <= 0 {
		return &UsageError{Name: "resolution", HintKey: "resolution", Reason: "resolution width and height must be positive integers"}
	}
	return nil
}

func validateAudioNormalize(value string) error {
	kind, rest, hasParams := strings.Cut(value, ":")
	if kind != "ebu" && kind != "peak" {
		return &UsageError{Name: "audio-normalize", HintKey: "audio_normalize", Reason: "audio-normalize must start with ebu or peak"}
	}
	if hasParams && strings.TrimSpace(rest) == "" {
		return &UsageError{Name: "audio-normalize", HintKey: "audio_normalize", Reason: "audio-normalize parameters cannot be empty"}
	}
	return nil
}

func validatePositiveRational(name, hintKey, value string) error {
	if numStr, denStr, isFrac := strings.Cut(value, "/"); isFrac {
		num, nOK := parsePlainPositiveDecimal(numStr)
		den, dOK := parsePlainPositiveDecimal(denStr)
		if !nOK || !dOK || num <= 0 || den <= 0 {
			return &UsageError{Name: name, HintKey: hintKey, Reason: name + " must be a finite positive number or fraction"}
		}
		return nil
	}
	if _, ok := parsePlainPositiveDecimal(value); !ok {
		return &UsageError{Name: name, HintKey: hintKey, Reason: name + " must be a finite positive number"}
	}
	return nil
}

func parsePlainPositiveDecimal(raw string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	for i := range len(raw) {
		switch raw[i] {
		case '_', 'x', 'X', 'p', 'P', ' ', '\t', '\r', '\n':
			return 0, false
		}
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0, false
	}
	return n, true
}

func validateCommaCount(name, value string, want int) error {
	if err := rejectOptionPrefix(name, value); err != nil {
		return err
	}
	parts := strings.Split(value, ",")
	if len(parts) != want {
		return &UsageError{Name: name, HintKey: "range_spec", Reason: fmt.Sprintf("%s expects %d comma-separated fields", name, want)}
	}
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			return &UsageError{Name: name, HintKey: "range_spec", Reason: name + " contains an empty field"}
		}
	}
	return nil
}

func validateMinCommas(name, value string, minCommas int) error {
	if err := rejectOptionPrefix(name, value); err != nil {
		return err
	}
	parts := strings.Split(value, ",")
	if len(parts) < minCommas+1 {
		return &UsageError{Name: name, HintKey: "set_action", Reason: name + " expects ACTION,START,END"}
	}
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			return &UsageError{Name: name, HintKey: "set_action", Reason: name + " contains an empty field"}
		}
	}
	return nil
}

func choiceError(name string, choices ...string) *UsageError {
	return &UsageError{
		Name:     name,
		Reason:   fmt.Sprintf("%s must be one of %s", name, strings.Join(choices, ", ")),
		HintKey:  "choices",
		HintData: map[string]any{"Field": name, "Choices": choices},
	}
}

func pairArg(args []string, flagName, value string) []string {
	if value == "" {
		return args
	}
	return append(args, flagName, value)
}

func boolArg(args []string, flagName string, enabled bool) []string {
	if enabled {
		return append(args, flagName)
	}
	return args
}
