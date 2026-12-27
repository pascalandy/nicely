package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// WriteRequest selects a destination and whether the run may replace it.
type WriteRequest struct{ Force, DryRun bool }

// Replacement is one word that hunspell replaced by its first suggestion.
type Replacement struct {
	Line     int
	From, To string
}

// replacement gives the text that takes the place of the word. A word after periods stays.
func (r Replacement) replacement() string {
	if afterPeriods(r.From) {
		return r.From
	}
	return complete(r.From, r.To)
}

// Fixed reports a planned or completed correction.
type Fixed struct {
	Overwrite    bool
	Bytes        int64
	Replacements []Replacement
	Lost         bool
}

// Fix writes a copy of the text with each misspelled word replaced by its first suggestion.
func (c Client) Fix(ctx context.Context, call provider.Call, input, output string, o Options, w WriteRequest) (Fixed, error) {
	checkDestination := platform.WatchOutput(output)
	if err := c.prerequisite(ctx, call); err != nil {
		return Fixed{}, err
	}
	text, f, err := readText(input, o.Format)
	if err != nil {
		return Fixed{}, err
	}
	if f.packed {
		return Fixed{}, &SubjectError{Code: CodeUnsupportedFormat, Subject: input}
	}
	if len(text) == 0 {
		return Fixed{}, &SubjectError{Code: CodeEmptyInput, Subject: input}
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return Fixed{}, &UsageError{Field: "output", Detail: err.Error()}
	}
	if err := checkDestination(); w.Force && err != nil {
		return Fixed{}, outputError(output, err)
	}
	out, err := target(output, w.Force)
	if err != nil {
		return Fixed{}, err
	}
	s, err := c.stage(ctx, call, input, text, f, o)
	if err != nil {
		return Fixed{}, err
	}
	defer s.close()
	result := Fixed{Overwrite: out.was != nil}
	if w.DryRun {
		return result, nil
	}
	ended, err := s.run(ctx, s.file, "-U")
	if err != nil {
		return Fixed{}, err
	}
	result.Lost = s.Lost
	if result.Replacements, err = parseReplacements(string(ended.Stderr)); err != nil {
		return Fixed{}, err
	}
	fixed := ended.Stdout
	// hunspell ends the last line even when the text does not.
	if text[len(text)-1] != '\n' {
		fixed = bytes.TrimSuffix(fixed, []byte("\n"))
	}
	corrected, proven := replay(string(text), string(fixed), result.Replacements)
	if !proven {
		return Fixed{}, &RuntimeError{Err: fmt.Errorf("the corrected text differs from the reported replacements")}
	}
	made := []Replacement{}
	for _, r := range result.Replacements {
		if !afterPeriods(r.From) {
			made = append(made, Replacement{r.Line, r.From, r.replacement()})
		}
	}
	result.Replacements = made
	result.Bytes, err = publish(out, []byte(corrected))
	return result, err
}

var replacedLine = regexp.MustCompile(`^Line ([0-9]+): (.+?) -> (.*)$`)

func parseReplacements(stderr string) ([]Replacement, error) {
	found := []Replacement{}
	for _, line := range splitLines(stderr) {
		if !strings.HasPrefix(line, "Line ") {
			continue
		}
		match := replacedLine.FindStringSubmatch(line)
		if match == nil {
			return nil, &RuntimeError{Err: fmt.Errorf("unexpected line of -U")}
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, &RuntimeError{Err: err}
		}
		found = append(found, Replacement{Line: number, From: match[2], To: match[3]})
	}
	return found, nil
}

// replay proves that the result is the text with the reported replacements, and with nothing else changed.
// It gives the text with each replacement in its complete form.
func replay(text, result string, replacements []Replacement) (string, bool) {
	before, after := strings.Split(text, "\n"), strings.Split(result, "\n")
	if len(before) != len(after) {
		return "", false
	}
	perLine := map[int][]Replacement{}
	for _, r := range replacements {
		if r.Line < 1 || r.Line > len(before) {
			return "", false
		}
		if r.From != r.To {
			perLine[r.Line] = append(perLine[r.Line], r)
		}
	}
	for i := range before {
		line, ok := replayLine(before[i], after[i], perLine[i+1], map[[2]int]bool{})
		if !ok {
			return "", false
		}
		after[i] = line
	}
	return strings.Join(after, "\n"), true
}

func replayLine(before, after string, steps []Replacement, failed map[[2]int]bool) (string, bool) {
	if len(steps) == 0 {
		return after, before == after
	}
	key := [2]int{len(before), len(steps)}
	if failed[key] {
		return "", false
	}
	step := steps[0]
	for at := 0; at <= len(before) && at <= len(after); at++ {
		if strings.HasPrefix(before[at:], step.From) && strings.HasPrefix(after[at:], step.To) {
			if rest, ok := replayLine(before[at+len(step.From):], after[at+len(step.To):], steps[1:], failed); ok {
				return before[:at] + step.replacement() + rest, true
			}
		}
		if at == len(before) || at == len(after) || before[at] != after[at] {
			break
		}
	}
	failed[key] = true
	return "", false
}

// Learned reports a planned or completed change of a personal dictionary.
type Learned struct {
	Overwrite    bool
	Bytes        int64
	Added, Known []string
}

// Learn adds words to a personal dictionary, and creates the file when it is missing.
func (c Client) Learn(ctx context.Context, call provider.Call, personal string, words []string, o Options, w WriteRequest) (Learned, error) {
	checkDestination := platform.WatchOutput(personal)
	if err := c.prerequisite(ctx, call); err != nil {
		return Learned{}, err
	}
	for _, word := range words {
		if err := checkWord(word); err != nil {
			return Learned{}, err
		}
	}
	if err := checkDestination(); w.Force && err != nil {
		return Learned{}, outputError(personal, err)
	}
	out, err := target(personal, w.Force)
	var usage *UsageError
	if errors.As(err, &usage) {
		usage.Field = "personal"
	}
	if err != nil {
		return Learned{}, err
	}
	old := []byte{}
	if out.was != nil {
		if old, err = readPersonal(personal); err != nil {
			return Learned{}, err
		}
	}
	result := Learned{Overwrite: out.was != nil, Added: []string{}, Known: []string{}}
	have := splitLines(string(old))
	commands := ""
	for _, word := range words {
		if slices.Contains(have, word) {
			result.Known = append(result.Known, word)
			continue
		}
		have = append(have, word)
		result.Added = append(result.Added, word)
		commands += "*" + word + "\n"
	}
	s, err := c.stage(ctx, call, personal, []byte(commands+"#\n"), formats["text"], o)
	if err != nil {
		return Learned{}, err
	}
	defer s.close()
	if len(result.Added) == 0 {
		return result, nil
	}
	// hunspell saves only to a personal dictionary that exists.
	list := filepath.Join(s.dir, "learned")
	if err := os.WriteFile(list, old, 0o600); err != nil {
		return Learned{}, &RuntimeError{Err: err}
	}
	if _, err := s.run(ctx, s.file, "-p", list, "-a"); err != nil {
		return Learned{}, err
	}
	if s.Lost {
		return Learned{}, &UsageError{Field: "encoding", Detail: "the dictionary encoding lacks a character of a word"}
	}
	saved, err := os.ReadFile(list)
	if err != nil {
		return Learned{}, &RuntimeError{Err: err}
	}
	if want := string(old) + strings.Join(result.Added, "\n") + "\n"; string(saved) != want {
		return Learned{}, &RuntimeError{Err: fmt.Errorf("the saved personal dictionary differs from the request")}
	}
	if w.DryRun {
		return result, nil
	}
	result.Bytes, err = publish(out, saved)
	return result, err
}

// destination is an output with the file that the caller allowed to replace, if any.
type destination struct {
	platform.FileOutput
	force bool
	was   fs.FileInfo
}

// target checks an output before the work. A file that another program makes later is not the one that the caller allowed.
func target(path string, force bool) (destination, error) {
	if err := (platform.FileOutput{Path: path, Replace: force}).Check(); err != nil {
		return destination{}, outputError(path, err)
	}
	was, err := os.Lstat(path)
	if err != nil {
		was = nil
	}
	return destination{platform.FileOutput{Path: path, Replace: was != nil}, force, was}, nil
}

// unchanged reports whether the file to replace is still the one that target saw.
func (d destination) unchanged() bool {
	if d.was == nil {
		return true
	}
	now, err := os.Lstat(d.Path)
	return err == nil && platform.Unchanged(d.was, now)
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &SubjectError{Code: CodeOutputConflict, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	default:
		return &UsageError{Field: "output", Detail: err.Error()}
	}
}

func publish(out destination, content []byte) (int64, error) {
	size, err := out.Publish(
		func(stage string) error { return os.WriteFile(stage, content, 0o600) },
		func(r io.Reader) error {
			got, err := io.ReadAll(r)
			if err == nil && !bytes.Equal(got, content) {
				err = fmt.Errorf("the staged file differs from the result")
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && !out.unchanged() {
				err = platform.ErrOutputChanged
			}
			return err
		},
	)
	if err == nil {
		return size, nil
	}
	if out.force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	for _, known := range []error{fs.ErrExist, fs.ErrPermission, platform.ErrOutputChanged} {
		if errors.Is(err, known) {
			return 0, outputError(out.Path, err)
		}
	}
	return 0, &RuntimeError{Err: err}
}
