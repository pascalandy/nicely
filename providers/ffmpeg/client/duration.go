package client

import (
	"math"
	"strconv"
	"strings"
)

// ValidateDuration validates FFmpeg signed duration/timestamp syntax:
// [+-](HH:MM:SS[.frac] | MM:SS[.frac] | S+[.frac][s|ms|us]) with 0..59 minute/second bounds.
func ValidateDuration(value, field string) error {
	_, err := parseFFmpegDurationMicros(value, field)
	return err
}

// ValidateNonNegativeDuration validates FFmpeg non-negative duration syntax (such as -t).
func ValidateNonNegativeDuration(value, field string) error {
	if value == "" {
		return nil
	}
	if value[0] == '-' {
		return &UsageError{Name: field, HintKey: "non_negative", Reason: field + " must be non-negative"}
	}
	_, err := parseFFmpegDurationMicros(value, field)
	return err
}

// ValidatePositiveDuration validates FFmpeg strictly positive duration syntax (such as -stats_period).
func ValidatePositiveDuration(value, field string) error {
	if value == "" {
		return nil
	}
	if value[0] == '-' {
		return positiveError(field)
	}
	micros, err := parseFFmpegDurationMicros(value, field)
	if err != nil {
		return err
	}
	if micros <= 0 {
		return positiveError(field)
	}
	return nil
}

func parseFFmpegDurationMicros(value, field string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	s := value
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return 0, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	if strings.IndexByte(s, ':') >= 0 {
		micros, ok := parseSexagesimalMicros(s)
		if !ok {
			return 0, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
		}
		return micros, nil
	}
	fracDigits := 6
	unitScale := int64(1_000_000)
	if rest, ok := strings.CutSuffix(s, "ms"); ok {
		s = rest
		fracDigits = 3
		unitScale = 1_000
	} else if rest, ok := strings.CutSuffix(s, "us"); ok {
		s = rest
		fracDigits = 0
		unitScale = 1
	} else if rest, ok := strings.CutSuffix(s, "s"); ok {
		s = rest
	}
	micros, ok := parseDecimalScaled(s, unitScale, fracDigits)
	if !ok {
		return 0, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	return micros, nil
}

func parseSexagesimalMicros(s string) (int64, bool) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var hours int64
	if len(parts) == 3 {
		if len(parts[0]) > 4 || !allDigits(parts[0]) {
			return 0, false
		}
		h, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return 0, false
		}
		hours = h
	}
	minPart := parts[len(parts)-2]
	if len(minPart) > 2 || !allDigits(minPart) {
		return 0, false
	}
	mins, err := strconv.ParseInt(minPart, 10, 64)
	if err != nil || mins >= 60 {
		return 0, false
	}
	secPart := parts[len(parts)-1]
	whole, _, _ := strings.Cut(secPart, ".")
	if len(whole) > 2 || !allDigits(whole) {
		return 0, false
	}
	secs, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || secs >= 60 {
		return 0, false
	}
	secMicros, ok := parseDecimalScaled(secPart, 1_000_000, 6)
	if !ok {
		return 0, false
	}
	if hours > (math.MaxInt64/1_000_000)/3600 {
		return 0, false
	}
	totalSecs := hours*3600 + mins*60
	if totalSecs > (math.MaxInt64-secMicros)/1_000_000 {
		return 0, false
	}
	return totalSecs*1_000_000 + secMicros, true
}

func parseDecimalScaled(s string, unitScale int64, fracDigits int) (int64, bool) {
	if s == "" {
		return 0, false
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if !allDigits(whole) {
		return 0, false
	}
	if hasDot && frac != "" && !allDigits(frac) {
		return 0, false
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > math.MaxInt64/unitScale {
		return 0, false
	}
	var fracVal int64
	if hasDot && fracDigits > 0 && frac != "" {
		take := min(len(frac), fracDigits)
		for i := range take {
			fracVal = fracVal*10 + int64(frac[i]-'0')
		}
		for range fracDigits - take {
			fracVal *= 10
		}
	}
	base := w * unitScale
	if base > math.MaxInt64-fracVal {
		return 0, false
	}
	return base + fracVal, true
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
