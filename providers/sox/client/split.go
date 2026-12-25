package client

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const maxParts = 999

// splitParts cuts one file at a fixed length, or at its silent places.
func splitParts(r Request) (task, error) {
	t := task{parts: true}
	every, quiet := r.Flags["every"], r.Flags["silence"]
	level := r.Flags["threshold"]
	if level == "" {
		level = "1"
	}
	switch {
	case (every == "") == (quiet == "") || every != "" && r.Flags["threshold"] != "":
		return t, invalid("split", "give --every or --silence")
	case every != "" && !number(0.01, maxSeconds)(every), quiet != "" && !number(0.01, maxSeconds)(quiet), !number(0, 100)(level):
		return t, invalid("split", "a value of split is out of range")
	case every != "":
		t.after = []string{"trim", "0", every}
	default:
		// Skip the silence before a part, then stop at the next silence of the given length.
		const sound = "0.01"
		t.after = []string{"silence", "1", sound, level + "%", "1", quiet, level + "%"}
	}
	t.after = append(t.after, ":", "newfile", ":", "restart")
	if err := r.sources(&t); err != nil {
		return t, err
	}
	t.match = func(list []loaded) (float64, error) {
		if every == "" {
			return -1, nil
		}
		seconds, _ := strconv.ParseFloat(every, 64)
		if float64(list[0].Samples)/list[0].Rate/seconds > maxParts {
			return 0, invalid("split", "more than %d parts", maxParts)
		}
		return float64(list[0].Samples) / list[0].Rate, nil
	}
	return t, r.output(&t)
}

var partNumber = regexp.MustCompile(`%([1-9]?)n`)

// partPath names one part. %n stands for its number, and %3n for three digits. Without it, the number comes before the extension.
func partPath(pattern string, n int) string {
	dir, base := filepath.Split(pattern)
	at := partNumber.FindStringSubmatchIndex(base)
	width := 3
	if at == nil {
		cut := len(base) - len(filepath.Ext(base))
		return dir + base[:cut] + pad(n, width) + base[cut:]
	}
	width = 2
	if at[3] > at[2] {
		width = int(base[at[2]] - '0')
	}
	return dir + base[:at[0]] + pad(n, width) + base[at[1]:]
}

func pad(n, width int) string {
	text := strconv.Itoa(n)
	return strings.Repeat("0", max(0, width-len(text))) + text
}

func (s *session) makeParts(r Request, t task, list []loaded, want float64, res *Result) error {
	s.count++
	stem := filepath.Join(s.dir, "part")
	rep, err := s.render(t, list, stem+"%4n."+t.out.name, res)
	if err != nil {
		return err
	}
	made, err := filepath.Glob(stem + "*")
	if err != nil {
		return err
	}
	slices.Sort(made)
	res.Files = nil
	total := 0.0
	for _, private := range made {
		f := File{Path: partPath(r.Output, len(res.Files)+1), private: private}
		err := s.finish(t, rep, &f)
		if _, empty := err.(*NoAudioError); empty { //nolint:errorlint // finish returns it bare.
			// A silent end gives a last part without audio.
			if err := os.Remove(private); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		total += float64(f.Samples) / f.Rate
		res.Files = append(res.Files, f)
	}
	switch {
	case len(res.Files) == 0:
		return &NoAudioError{}
	case len(res.Files) > maxParts:
		return invalid("split", "more than %d parts", maxParts)
	case want >= 0 && !t.sameLength(want, total, res.Files[0].Sound, len(res.Files)):
		return drift("the parts do not add up to the input")
	}
	expected := list[0].commentText
	res.CommentsKept = expected == "" || sameComments(expected, res.Files[0].commentText)
	return s.reserve(r, t.read, res.Files)
}
