package client

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	timeText  = `(\d+:\d{2}:\d{2}(\.\d{1,9})?|\d+(\.\d+)?s)`
	rangeText = `\+?(%[1]s)?-(%[1]s)?`
)

// splitModes maps each flag that chooses where to split to its form. The caller gives exactly one.
var splitModes = []struct {
	flag, prefix string
	form         *regexp.Regexp
}{
	{"size", "size:", regexp.MustCompile(`^0*[1-9]\d*[kmgKMG]?$`)},
	{"duration", "duration:", regexp.MustCompile(`^` + timeText + `$`)},
	{"at", "timestamps:", listOf(timeText)},
	{"parts", "parts:", listOf(fmt.Sprintf(rangeText, timeText))},
	{"frames", "frames:", listOf(`\d+`)},
	{"frame-parts", "parts-frames:", listOf(fmt.Sprintf(rangeText, `\d+`))},
	{"chapters", "chapters:", regexp.MustCompile(`^(all|\d+(,\d+)*)$`)},
}

func listOf(item string) *regexp.Regexp { return regexp.MustCompile(`^` + item + `(,` + item + `)*$`) }

// nanoseconds reads HH:MM:SS.n or a number of seconds, in a form that a pattern already checked.
func nanoseconds(text string) int64 {
	if seconds, found := strings.CutSuffix(text, "s"); found {
		value, _ := strconv.ParseFloat(seconds, 64)
		return int64(value * 1e9)
	}
	parts := strings.Split(text, ":")
	hours, _ := strconv.ParseInt(parts[0], 10, 32)
	minutes, _ := strconv.ParseInt(parts[1], 10, 32)
	value, _ := strconv.ParseFloat(parts[2], 64)
	return hours*int64(time.Hour) + minutes*int64(time.Minute) + int64(value*1e9)
}

// where gives the argument of --split, and refuses points that are not in order.
func where(flags map[string]string) (mode, argument string, points []int64, err error) {
	for _, m := range splitModes {
		text, set := flags[m.flag]
		if !set {
			continue
		}
		if mode != "" {
			return "", "", nil, invalid("split-mode", "--%s, --%s", mode, m.flag)
		}
		if !m.form.MatchString(text) {
			return "", "", nil, invalid("split-"+m.flag, "--%s %s", m.flag, text)
		}
		mode, argument = m.flag, m.prefix+text
		if points, err = splitPoints(mode, text); err != nil {
			return "", "", nil, err
		}
	}
	if mode == "" {
		return "", "", nil, invalid("split-mode", "no split point")
	}
	return mode, argument, points, nil
}

// splitPoints gives the start of each new part after the first one.
func splitPoints(mode, text string) ([]int64, error) {
	if mode == "size" || text == "all" {
		return nil, nil
	}
	read := nanoseconds
	if mode == "frames" || mode == "frame-parts" || mode == "chapters" {
		read = func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	}
	var starts []int64
	last := int64(0)
	for i, item := range strings.Split(text, ",") {
		start, end, ranged := strings.Cut(strings.TrimPrefix(item, "+"), "-")
		at := last
		if start != "" {
			at = read(start)
		}
		// A range can start where the last one ends. A single point must pass the last one.
		if at < last || !ranged && at == last {
			return nil, invalid("split-"+mode, "--%s %s", mode, text)
		}
		last = at
		if ranged && end != "" {
			if last = read(end); last <= at {
				return nil, invalid("split-"+mode, "--%s %s", mode, text)
			}
		} else if ranged && i < strings.Count(text, ",") {
			return nil, invalid("split-"+mode, "--%s %s", mode, text)
		}
		starts = append(starts, at)
	}
	return starts, nil
}

// reachable refuses a point after the end of the input, for which mkvmerge writes fewer files without a word.
func (m Media) reachable(mode, text string, points []int64, path string) error {
	last := int64(0)
	if len(points) > 0 {
		last = points[len(points)-1]
	}
	length, frames := m.Container.Properties.Duration, m.videoFrames()
	for _, t := range m.Tracks {
		if t.Codec == "FLAC" {
			return refused(CodeIncompatible, "split-codec", path, "track %d is FLAC", t.ID)
		}
	}
	switch mode {
	case "at", "parts", "duration":
		if length > 0 && last >= length {
			return refused(CodeNoContent, "split-end", path, "--%s %s", mode, text)
		}
	case "frames", "frame-parts":
		if m.Count(video) == 0 {
			return refused(CodeNoContent, "split-video", path, "--%s %s", mode, text)
		}
		if frames > 0 && last > frames {
			return refused(CodeNoContent, "split-end", path, "--%s %s", mode, text)
		}
	case "chapters":
		if m.ChapterCount() == 0 || last > int64(m.ChapterCount()) {
			return refused(CodeNoContent, "split-chapters", path, "--%s %s", mode, text)
		}
	}
	return nil
}

// asked gives the number of parts that the points ask for, and 0 when they set only the longest part.
func asked(mode, text string) int {
	switch items := len(strings.Split(text, ",")); mode {
	case "at", "frames":
		return items + 1
	case "parts", "frame-parts":
		return items
	}
	return 0
}

// chapterPoints turns chapter numbers, or all, into the times where the chapters start. Starts holds them in order.
// No split falls on the start of the file, and chapters of two editions that start together give one point.
func chapterPoints(text string, starts []int64) string {
	var points []string
	for _, start := range slices.Compact(slices.Clone(starts)) {
		chosen := text == "all" || slices.ContainsFunc(strings.Split(text, ","), func(item string) bool {
			n, err := strconv.Atoi(item)
			return err == nil && n > 0 && n <= len(starts) && starts[n-1] == start
		})
		if start > 0 && chosen {
			at := time.Duration(start)
			points = append(points, fmt.Sprintf("%02d:%02d:%02d.%09d", at/time.Hour, at/time.Minute%60, at/time.Second%60, at%time.Second))
		}
	}
	return strings.Join(points, ",")
}
