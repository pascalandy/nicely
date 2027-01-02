package client

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type cue struct {
	start, end int64
	index      int64
	text       string
}

func readCues(path string) []cue {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	b, err := readBounded(f)
	if err != nil {
		return nil
	}
	return parseCues(b)
}

const stamp = `([0-9]{2,6}):([0-5][0-9]):([0-5][0-9]),([0-9]{3})`

var (
	blankLines = regexp.MustCompile(`\n{2,}`)
	header     = regexp.MustCompile(`(?m)^([0-9]+)\n` + stamp + ` --> ` + stamp + `$`)
)

func millis(fields []string) int64 {
	var n int64
	for i, m := range []int64{1, 60, 60, 1000} {
		v, _ := strconv.ParseInt(fields[i], 10, 64)
		n = n*m + v
	}
	return n
}

// Locate numbered timestamps because captions can contain blank lines.
func parseCues(b []byte) []cue {
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil
	}
	s := strings.Trim(strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n"), "\n")
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	var cues []cue
	for s != "" {
		m := header.FindStringSubmatch(s)
		if m == nil || !strings.HasPrefix(s, m[0]) {
			return nil
		}
		s = strings.TrimPrefix(s, m[0])
		next := header.FindStringIndex(s)
		end := len(s)
		if next != nil {
			end = next[0]
		}
		index, _ := strconv.ParseInt(m[1], 10, 64)
		item := cue{start: millis(m[2:6]), end: millis(m[6:10]), index: index, text: blankLines.ReplaceAllString(strings.Trim(s[:end], "\n"), "\n")}
		if item.start >= item.end || strings.TrimSpace(item.text) == "" || strings.Contains(item.text, "-->") {
			return nil
		}
		cues = append(cues, item)
		s = s[end:]
	}
	return normalizeCues(cues)
}

func (r Request) matches(b []byte) bool {
	result := parseCues(b)
	if len(result) == 0 {
		return false
	}
	if r.Kind == "extract" {
		return true
	}
	if r.Kind == "merge" {
		return r.merged(result)
	}
	if len(result) != len(r.input) {
		return false
	}
	input := r.input
	shift := result[0].start - input[0].start
	if r.Kind == "offset" && shift != offsetMillis(r.Seconds) {
		return false
	}
	for i, want := range input {
		want.start += shift
		want.end += shift
		if want.start != result[i].start || want.end != result[i].end || want.text != result[i].text {
			return false
		}
	}
	return true
}

func offsetMillis(seconds float64) int64 {
	return int64(math.Floor(math.RoundToEven(seconds*1_000_000) / 1_000))
}

func normalizeCues(cues []cue) []cue {
	sort.SliceStable(cues, func(i, j int) bool {
		if cues[i].start != cues[j].start {
			return cues[i].start < cues[j].start
		}
		if cues[i].end != cues[j].end {
			return cues[i].end < cues[j].end
		}
		return cues[i].index < cues[j].index
	})
	return cues
}

// Paired captions use the reference interval and put the reference text first.
func (r Request) merged(result []cue) bool {
	refs, inputs := r.reference, r.input
	var shift int64
	haveShift := false
	for _, got := range result {
		if len(refs) > 0 && got.start == refs[0].start && got.end == refs[0].end {
			ref := refs[0]
			if got.text == ref.text {
				refs = refs[1:]
				continue
			}
			if len(inputs) > 0 && got.text == ref.text+"\n"+inputs[0].text {
				refs, inputs = refs[1:], inputs[1:]
				continue
			}
		}
		if len(inputs) == 0 || got.text != inputs[0].text || got.end-got.start != inputs[0].end-inputs[0].start {
			return false
		}
		delta := got.start - inputs[0].start
		if haveShift && delta != shift {
			return false
		}
		shift, haveShift = delta, true
		inputs = inputs[1:]
	}
	return len(refs) == 0 && len(inputs) == 0
}
