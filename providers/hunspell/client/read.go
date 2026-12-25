package client

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Listing is the answer of a mode that prints one item per line.
type Listing struct {
	Items []string
	Lost  bool
}

// Mode is one hunspell mode that prints one item per line.
type Mode []string

// Modes that List runs.
var (
	Misspelled   = Mode{"-l"}
	Accepted     = Mode{"-G"}
	BadLines     = Mode{"-L"}
	CorrectLines = Mode{"-L", "-G"}
)

// List prints words or lines of one text, as the mode selects them.
func (c Client) List(ctx context.Context, call provider.Call, input string, o Options, mode Mode) (Listing, error) {
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return Listing{}, err
	}
	defer s.close()
	items, err := s.lines(ctx, mode...)
	if slices.Equal(mode, Misspelled) {
		for i, word := range items {
			items[i], _ = barePair(word, nil)
		}
	}
	return Listing{Items: items, Lost: s.Lost}, err
}

func (c Client) start(ctx context.Context, call provider.Call, input string, o Options) (*session, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return nil, err
	}
	return c.open(ctx, call, input, o)
}

// Entries returns the misspelled entries of a list with one word per line.
// hunspell -w judges a line by its first word, so a line with several words is refused.
func (c Client) Entries(ctx context.Context, call provider.Call, input string, o Options) (Listing, error) {
	o.Format = "text"
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return Listing{}, err
	}
	defer s.close()
	report, err := s.check(ctx)
	if err != nil {
		return Listing{}, err
	}
	for i, words := range report.perLine {
		if words > 1 {
			return Listing{}, &SubjectError{Code: CodeNotOneWord, Subject: input, Line: i + 1}
		}
	}
	items, err := s.lines(ctx, "-w")
	return Listing{Items: items, Lost: s.Lost}, err
}

// Location is one misspelled word with its line and the first suggestion, if any.
type Location struct {
	Line             int
	Word, Suggestion string
}

var located = regexp.MustCompile(`^:([0-9]+): Locate: (.+?)(?: \| Try: (.*))?$`)

// Locate returns the line and the first suggestion of each misspelled word.
func (c Client) Locate(ctx context.Context, call provider.Call, input string, o Options) ([]Location, bool, error) {
	s, err := c.start(ctx, call, input, o)
	if err != nil {
		return nil, false, err
	}
	defer s.close()
	lines, err := s.lines(ctx, "-u3")
	if err != nil {
		return nil, false, err
	}
	found := make([]Location, 0, len(lines))
	for _, line := range lines {
		rest, named := strings.CutPrefix(line, s.file)
		match := located.FindStringSubmatch(rest)
		if !named || match == nil {
			return nil, false, &RuntimeError{Err: fmt.Errorf("unexpected line of -u3")}
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, false, &RuntimeError{Err: err}
		}
		word, suggestion := barePair(match[2], []string{match[3]})
		found = append(found, Location{Line: number, Word: word, Suggestion: suggestion[0]})
	}
	return found, s.Lost, nil
}

var sedLine = regexp.MustCompile(`^[0-9]+s/.+/.*/g; # `)

// SedScript returns the replacements of the first suggestions as a sed script.
func (c Client) SedScript(ctx context.Context, call provider.Call, input string, o Options) (Listing, error) {
	found, err := c.List(ctx, call, input, o, Mode{"-u2"})
	if err != nil {
		return found, err
	}
	for i, line := range found.Items {
		if !sedLine.MatchString(line) {
			return found, &RuntimeError{Err: fmt.Errorf("unexpected line of -u2")}
		}
		found.Items[i] = keepSedPeriods(line)
	}
	return found, nil
}
