package client

import (
	"strconv"
	"strings"
)

// ValidateDuration validates FFmpeg signed duration/timestamp syntax:
// [+-](HH:MM:SS[.frac] | MM:SS[.frac] | S+[.frac][s|ms|us]) with 0..59 minute/second bounds.
func ValidateDuration(value, field string) error {
	_, err := parseFFmpegDuration(value, field)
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
	_, err := parseFFmpegDuration(value, field)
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
	nonZero, err := parseFFmpegDuration(value, field)
	if err != nil {
		return err
	}
	if !nonZero {
		return positiveError(field)
	}
	return nil
}

func parseFFmpegDuration(value, field string) (bool, error) {
	if value == "" {
		return false, nil
	}
	s := value
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return false, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	if strings.IndexByte(s, ':') >= 0 {
		nonZero, ok := validSexagesimal(s)
		if !ok {
			return false, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
		}
		return nonZero, nil
	}
	if rest, ok := strings.CutSuffix(s, "ms"); ok {
		s = rest
	} else if rest, ok := strings.CutSuffix(s, "us"); ok {
		s = rest
	} else if rest, ok := strings.CutSuffix(s, "s"); ok {
		s = rest
	}
	nonZero, ok := validDecimal(s)
	if !ok {
		return false, &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	return nonZero, nil
}

func validSexagesimal(s string) (bool, bool) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return false, false
	}
	nonZero := false
	if len(parts) == 3 {
		if !allDigits(parts[0]) {
			return false, false
		}
		nonZero = nonZero || hasNonZeroDigit(parts[0])
	}
	minPart := parts[len(parts)-2]
	if !allDigits(minPart) {
		return false, false
	}
	mins, err := strconv.Atoi(minPart)
	if err != nil || mins >= 60 {
		return false, false
	}
	nonZero = nonZero || mins > 0
	secPart := parts[len(parts)-1]
	secNZ, ok := validDecimal(secPart)
	if !ok {
		return false, false
	}
	secWhole, _, _ := strings.Cut(secPart, ".")
	if secWhole != "" {
		secs, err := strconv.Atoi(secWhole)
		if err != nil || secs >= 60 {
			return false, false
		}
	}
	return nonZero || secNZ, true
}

func validDecimal(s string) (bool, bool) {
	if s == "" {
		return false, false
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if !hasDot {
		if !allDigits(whole) {
			return false, false
		}
		return hasNonZeroDigit(whole), true
	}
	if whole == "" && frac == "" {
		return false, false
	}
	if whole != "" && !allDigits(whole) {
		return false, false
	}
	if frac != "" && !allDigits(frac) {
		return false, false
	}
	return hasNonZeroDigit(whole) || hasNonZeroDigit(frac), true
}

func hasNonZeroDigit(s string) bool {
	for i := range len(s) {
		if s[i] >= '1' && s[i] <= '9' {
			return true
		}
	}
	return false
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
