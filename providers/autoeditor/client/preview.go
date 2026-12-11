package client

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// LengthMetric holds one duration/frame/percent row of `auto-editor --preview`.
type LengthMetric struct {
	Duration string  `json:"duration"`
	Seconds  float64 `json:"seconds"`
	Frames   float64 `json:"frames"`
	Percent  float64 `json:"percent"`
}

// SegmentMetric holds one duration/frame row under clips or cuts.
type SegmentMetric struct {
	Duration string  `json:"duration"`
	Seconds  float64 `json:"seconds"`
	Frames   float64 `json:"frames"`
}

// PreviewLength holds input, output, and diff measurements.
type PreviewLength struct {
	Input  LengthMetric `json:"input"`
	Output LengthMetric `json:"output"`
	Diff   LengthMetric `json:"diff"`
}

// SegmentStats holds counts and optional min/max/median/average spans.
type SegmentStats struct {
	Amount   int            `json:"amount"`
	Smallest *SegmentMetric `json:"smallest,omitempty"`
	Largest  *SegmentMetric `json:"largest,omitempty"`
	Median   *SegmentMetric `json:"median,omitempty"`
	Average  *SegmentMetric `json:"average,omitempty"`
}

// PreviewResult holds parsed cut statistics from `auto-editor --preview`.
type PreviewResult struct {
	Length   PreviewLength `json:"length"`
	Clips    SegmentStats  `json:"clips"`
	Cuts     SegmentStats  `json:"cuts"`
	Warnings []string      `json:"-"`
}

// Preview computes edit statistics without writing any output file.
func (c *Client) Preview(ctx context.Context, inputs []string, opts EditOpts, timeout time.Duration) (PreviewResult, error) {
	if len(inputs) == 0 {
		return PreviewResult{}, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	args := make([]string, 0, len(inputs)+16)
	for _, path := range inputs {
		if err := ValidateInputFile(path, "input"); err != nil {
			return PreviewResult{}, err
		}
		args = append(args, safeFileArg(path))
	}
	editArgs, err := BuildEditArgs(opts)
	if err != nil {
		return PreviewResult{}, err
	}
	args = append(args, editArgs...)
	args = append(args, "--preview")
	raw, warnings, err := c.invoke(ctx, invokeOpts{input: inputs[0], output: smallOutput, allowLicense: true, timeout: timeout}, args...)
	if err != nil {
		return PreviewResult{}, err
	}
	res, err := parsePreview(string(raw.stdout))
	if err != nil {
		return PreviewResult{}, err
	}
	res.Warnings = warnings
	return res, nil
}

func parsePreview(text string) (PreviewResult, error) {
	var res PreviewResult
	section := ""
	seenLength := 0
	seenClips, seenCuts := false, false
	for rawLine := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		switch line {
		case "length:":
			section = "length"
			continue
		case "clips:":
			section = "clips"
			continue
		case "cuts:":
			section = "cuts"
			continue
		}
		item, ok := strings.CutPrefix(line, "-")
		if !ok {
			return PreviewResult{}, malformed("preview output")
		}
		key, val, ok := strings.Cut(strings.TrimSpace(item), ":")
		if !ok {
			return PreviewResult{}, malformed("preview output")
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch section {
		case "length":
			m, err := parseLengthMetric(val)
			if err != nil {
				return PreviewResult{}, err
			}
			switch key {
			case "input":
				res.Length.Input = m
				seenLength |= 1
			case "output":
				res.Length.Output = m
				seenLength |= 2
			case "diff":
				res.Length.Diff = m
				seenLength |= 4
			default:
				return PreviewResult{}, malformed("preview length")
			}
		case "clips":
			if err := applySegmentField(&res.Clips, &seenClips, key, val); err != nil {
				return PreviewResult{}, err
			}
		case "cuts":
			if err := applySegmentField(&res.Cuts, &seenCuts, key, val); err != nil {
				return PreviewResult{}, err
			}
		default:
			return PreviewResult{}, malformed("preview output")
		}
	}
	if seenLength != 7 || !seenClips || !seenCuts {
		return PreviewResult{}, malformed("preview output")
	}
	return res, nil
}

func applySegmentField(stats *SegmentStats, seenAmount *bool, key, val string) error {
	if key == "amount" {
		n, err := strconv.Atoi(val)
		if err != nil || n < 0 {
			return malformed("preview segment count")
		}
		stats.Amount = n
		*seenAmount = true
		return nil
	}
	m, err := parseSegmentMetric(val)
	if err != nil {
		return err
	}
	switch key {
	case "smallest":
		stats.Smallest = &m
	case "largest":
		stats.Largest = &m
	case "median":
		stats.Median = &m
	case "average":
		stats.Average = &m
	default:
		return malformed("preview segment stat")
	}
	return nil
}

func parseLengthMetric(raw string) (LengthMetric, error) {
	fields := strings.Fields(raw)
	if len(fields) != 3 {
		return LengthMetric{}, malformed("preview length metric")
	}
	secs, err := parseTimecodeSeconds(fields[0])
	if err != nil {
		return LengthMetric{}, err
	}
	frames, err := parseParenFloat(fields[1])
	if err != nil {
		return LengthMetric{}, err
	}
	pctStr, ok := strings.CutSuffix(fields[2], "%")
	if !ok {
		return LengthMetric{}, malformed("preview percent")
	}
	pct, err := strconv.ParseFloat(pctStr, 64)
	if err != nil {
		return LengthMetric{}, malformed("preview percent")
	}
	return LengthMetric{Duration: fields[0], Seconds: secs, Frames: frames, Percent: pct}, nil
}

func parseSegmentMetric(raw string) (SegmentMetric, error) {
	fields := strings.Fields(raw)
	if len(fields) != 2 {
		return SegmentMetric{}, malformed("preview segment metric")
	}
	secs, err := parseTimecodeSeconds(fields[0])
	if err != nil {
		return SegmentMetric{}, err
	}
	frames, err := parseParenFloat(fields[1])
	if err != nil {
		return SegmentMetric{}, err
	}
	return SegmentMetric{Duration: fields[0], Seconds: secs, Frames: frames}, nil
}

func parseParenFloat(raw string) (float64, error) {
	inner, ok := strings.CutPrefix(raw, "(")
	if !ok {
		return 0, malformed("preview frame count")
	}
	inner, ok = strings.CutSuffix(inner, ")")
	if !ok {
		return 0, malformed("preview frame count")
	}
	v, err := strconv.ParseFloat(inner, 64)
	if err != nil {
		return 0, malformed("preview frame count")
	}
	return v, nil
}

func parseTimecodeSeconds(tc string) (float64, error) {
	sign := 1.0
	if rest, neg := strings.CutPrefix(tc, "-"); neg {
		sign = -1.0
		tc = rest
	}
	parts := strings.Split(tc, ":")
	if len(parts) != 3 {
		return 0, malformed("preview timecode")
	}
	h, hErr := strconv.ParseFloat(parts[0], 64)
	m, mErr := strconv.ParseFloat(parts[1], 64)
	s, sErr := strconv.ParseFloat(parts[2], 64)
	if hErr != nil || mErr != nil || sErr != nil {
		return 0, malformed("preview timecode")
	}
	return sign * (h*3600 + m*60 + s), nil
}
