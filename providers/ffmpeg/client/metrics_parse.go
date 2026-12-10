package client

import (
	"strconv"
	"strings"
)

func parseProgress(text string) (*ProgressInfo, error) {
	var p ProgressInfo
	found := false
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		key, val, ok := strings.Cut(trimmed, "=")
		if !ok {
			return nil, malformed("progress line")
		}
		val = strings.TrimSpace(val)
		found = true
		var err error
		switch key {
		case "frame":
			p.Frame, err = parseProgressInt(val)
		case "out_time":
			p.OutTime = val
		case "out_time_us":
			p.OutTimeUS, err = parseProgressInt(val)
		case "dup_frames":
			p.DupFrames, err = parseProgressInt(val)
		case "drop_frames":
			p.DropFrames, err = parseProgressInt(val)
		case "speed":
			p.Speed = val
		case "progress":
			p.Status = val
		}
		if err != nil {
			return nil, malformed("progress value")
		}
	}
	if !found || p.Status == "" {
		return nil, malformed("progress output")
	}
	return &p, nil
}

func parseProgressInt(val string) (int64, error) {
	if val == "N/A" {
		return 0, nil
	}
	return strconv.ParseInt(val, 10, 64)
}

func parseBenchmark(stderr string) (*BenchmarkInfo, error) {
	var b BenchmarkInfo
	hasTimes := false
	for line := range strings.SplitSeq(stderr, "\n") {
		normalized := stripLevelPrefix(strings.TrimSpace(line))
		rest, ok := strings.CutPrefix(normalized, "bench:")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if val, ok := strings.CutPrefix(rest, "maxrss="); ok {
			val, stripped := strings.CutSuffix(val, "KiB")
			if !stripped {
				return nil, malformed("benchmark maxrss")
			}
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				return nil, malformed("benchmark maxrss")
			}
			b.MaxRSSKiB = n
			continue
		}
		if _, ok := strings.CutPrefix(rest, "utime="); ok {
			if err := parseBenchmarkTimes(rest, &b); err != nil {
				return nil, err
			}
			hasTimes = true
			continue
		}
		b.TaskLines++
	}
	if !hasTimes {
		return nil, malformed("benchmark output")
	}
	return &b, nil
}

func parseBenchmarkTimes(rest string, b *BenchmarkInfo) error {
	var gotU, gotS, gotR bool
	for field := range strings.FieldsSeq(rest) {
		switch {
		case isPrefixed(field, "utime="):
			n, err := parseBenchSeconds(field, "utime=")
			if err != nil {
				return err
			}
			b.UserSeconds, gotU = n, true
		case isPrefixed(field, "stime="):
			n, err := parseBenchSeconds(field, "stime=")
			if err != nil {
				return err
			}
			b.SysSeconds, gotS = n, true
		case isPrefixed(field, "rtime="):
			n, err := parseBenchSeconds(field, "rtime=")
			if err != nil {
				return err
			}
			b.RealSeconds, gotR = n, true
		}
	}
	if !gotU || !gotS || !gotR {
		return malformed("benchmark timings")
	}
	return nil
}

func isPrefixed(s, prefix string) bool {
	_, ok := strings.CutPrefix(s, prefix)
	return ok
}

func parseBenchSeconds(field, prefix string) (float64, error) {
	raw, ok := strings.CutPrefix(field, prefix)
	if !ok {
		return 0, malformed("benchmark seconds")
	}
	raw, ok = strings.CutSuffix(raw, "s")
	if !ok {
		return 0, malformed("benchmark seconds")
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, malformed("benchmark seconds")
	}
	return n, nil
}
