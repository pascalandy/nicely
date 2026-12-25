package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Changed reports a planned or completed change of a journal.
type Changed struct {
	Path       string
	Created    bool
	Bytes      int64
	Total      int
	Entry      Entry
	Added      int
	Skipped    int
	Duplicates int
}

// squeeze removes white space, because jrnl moves the line end between the title and the body.
func squeeze(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
}

// ledger is a journal that a call changes, with the file to replace.
type ledger struct {
	*book
	place destination
	made  bool
}

func (c Client) ledger(ctx context.Context, call provider.Call, from Source) (*ledger, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return nil, err
	}
	j, err := pick(from.Config, from.Journal)
	if err != nil {
		return nil, err
	}
	l := &ledger{made: j.Kind == KindMissing}
	path := j.Path
	var text []byte
	if !l.made {
		// A journal is often a link into a synced folder. Replace the file, and keep the link.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return nil, checkFile("journal", j.Path)
		}
	}
	if l.place, err = target(path, !l.made); err != nil {
		var exists *OverwriteRequiredError
		if errors.As(err, &exists) {
			return nil, &SubjectError{Code: CodeOutputConflict, Subject: path}
		}
		var usage *UsageError
		if errors.As(err, &usage) {
			usage.Field = "place"
		}
		return nil, err
	}
	// A journal that another program makes first is a conflict, and no output to replace.
	l.place.force = true
	if !l.made {
		if err := writable(path); err != nil {
			return nil, err
		}
		if text, err = readText("journal", path); err != nil {
			return nil, err
		}
	}
	s, err := c.session(j.Path)
	if err != nil {
		return nil, err
	}
	if l.book, err = s.open(ctx, "journal", j.Path, j.settings, text); err != nil {
		s.close()
		return nil, err
	}
	return l, nil
}

// writable refuses a journal that jrnl itself could not change. A replacement would ignore its mode.
func writable(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		return file.Close()
	}
	if errors.Is(err, fs.ErrPermission) {
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	}
	return &RuntimeError{Err: err}
}

// save replaces the journal with the private copy that jrnl changed.
func (l *ledger) save(result Changed, w WriteRequest) (Changed, error) {
	result.Path, result.Created = l.place.Path, l.made
	if w.DryRun {
		return result, nil
	}
	text, err := os.ReadFile(l.file)
	if err != nil {
		return result, &RuntimeError{Err: err}
	}
	result.Bytes, err = l.place.publish(text)
	return result, err
}

// Add writes one entry. The dry run does the same work on the private copy, so it shows the entry.
func (c Client) Add(ctx context.Context, call provider.Call, from Source, t Text, w WriteRequest) (Changed, error) {
	argument, err := t.argument()
	if err != nil {
		return Changed{}, err
	}
	l, err := c.ledger(ctx, call, from)
	if err != nil {
		return Changed{}, err
	}
	defer l.close()
	exact := t
	if t.Starred && t.Date != "" && t.Date != "now" {
		if exact.Date, err = l.exactDate(ctx, l.set, t.Date); err != nil {
			return Changed{}, err
		}
		if argument, err = exact.argument(); err != nil {
			return Changed{}, err
		}
	}
	if midnight.MatchString(exact.Date) {
		if l.config, err = l.session.config("journal", l.set.atMidnight(), map[string]any{"default": l.file}); err != nil {
			return Changed{}, err
		}
	}
	if _, err := l.run(ctx, l.config, argument); err != nil {
		return Changed{}, err
	}
	after, err := l.read(ctx)
	if err != nil {
		return Changed{}, err
	}
	lost, added := compare(l.entries, after)
	if len(lost) > 0 {
		return Changed{}, &SubjectError{Code: CodeUnsafeRewrite, Subject: l.input}
	}
	if len(added) != 1 {
		return Changed{}, &SubjectError{Code: CodeTextChanged, Subject: t.Body}
	}
	got, want := squeeze(added[0].Title+added[0].Body), squeeze(t.Body)
	if t.Date != "" && (got == squeeze(t.Date+":")+want || got == squeeze(t.Date+"*:")+want) {
		return Changed{}, &SubjectError{Code: CodeDateNotRead, Subject: t.Date}
	}
	if added[0].Date < "1000" {
		// jrnl reads a bare number as a year, so 12 gives the year 12.
		return Changed{}, &SubjectError{Code: CodeDateNotRead, Subject: t.Date}
	}
	if got != want || added[0].Starred != t.Starred {
		return Changed{}, &SubjectError{Code: CodeTextChanged, Subject: t.Body}
	}
	return l.save(Changed{Entry: added[0], Total: len(after), Added: 1}, w)
}

// Import adds the entries of another jrnl text file.
func (c Client) Import(ctx context.Context, call provider.Call, from Source, input string, w WriteRequest) (Changed, error) {
	l, err := c.ledger(ctx, call, from)
	if err != nil {
		return Changed{}, err
	}
	defer l.close()
	text, err := readText("input", input)
	if err != nil {
		return Changed{}, err
	}
	if err := distinct(l.place.Path, input); err != nil {
		return Changed{}, err
	}
	other, err := l.open(ctx, "input", input, l.set, text)
	if err != nil {
		return Changed{}, err
	}
	if len(other.entries) == 0 {
		return Changed{}, &SubjectError{Code: CodeNoEntries, Subject: input}
	}
	if _, err := l.run(ctx, l.config, "--import", "--file", other.file); err != nil {
		return Changed{}, err
	}
	after, err := l.read(ctx)
	if err != nil {
		return Changed{}, err
	}
	// jrnl keeps one of several equal entries. Every other loss is damage.
	have := map[string]bool{}
	for _, e := range after {
		have[e.key()] = true
	}
	for _, e := range l.entries {
		if !have[e.key()] {
			return Changed{}, &SubjectError{Code: CodeUnsafeRewrite, Subject: l.input}
		}
	}
	for _, e := range other.entries {
		if !have[e.key()] {
			return Changed{}, &SubjectError{Code: CodeUnsafeRewrite, Subject: input}
		}
	}
	dropped, added := compare(l.entries, after)
	if _, foreign := compare(other.entries, added); len(foreign) > 0 {
		return Changed{}, errShape
	}
	result := Changed{Total: len(after), Added: len(added), Skipped: len(other.entries) - len(added), Duplicates: len(dropped)}
	if len(dropped) > 0 && !w.Force {
		return Changed{}, &OverwriteRequiredError{Path: l.input}
	}
	if len(added)+len(dropped) == 0 {
		result.Path = l.place.Path
		return result, nil
	}
	return l.save(result, w)
}
