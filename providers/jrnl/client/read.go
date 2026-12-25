package client

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Source names one journal of one config.
type Source struct{ Config, Journal string }

// load opens a private copy of an existing journal. The caller checked the program.
func (c Client) load(ctx context.Context, from Source) (*book, error) {
	j, err := pick(from.Config, from.Journal)
	if err != nil {
		return nil, err
	}
	text, err := readText("journal", j.Path)
	if err != nil {
		return nil, err
	}
	s, err := c.session(j.Path)
	if err != nil {
		return nil, err
	}
	b, err := s.open(ctx, "journal", j.Path, j.settings, text)
	if err != nil {
		s.close()
	}
	return b, err
}

func readText(field, path string) ([]byte, error) {
	if err := checkFile(field, path); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > sizeLimit {
		return nil, &UsageError{Field: field, Detail: "the file is larger than 64 MB"}
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	return text, nil
}

// choose checks the filters and returns their arguments with the entries that they select.
func (b *book) choose(ctx context.Context, f Filter) ([]string, []Entry, error) {
	args, err := f.arguments(b.set.tagSymbols)
	if err != nil {
		return nil, nil, err
	}
	if len(args) == 0 || len(b.entries) == 0 {
		return args, b.entries, nil
	}
	found, err := b.read(ctx, args...)
	if err != nil {
		return nil, nil, err
	}
	if _, foreign := compare(b.entries, found); len(foreign) > 0 {
		return nil, nil, errShape
	}
	return args, found, nil
}

// Found holds the selected entries and the size of the whole journal.
type Found struct {
	Entries []Entry
	Total   int
}

// selected opens a journal and selects entries. The caller closes the book.
func (c Client) selected(ctx context.Context, from Source, f Filter) (*book, []string, []Entry, error) {
	b, err := c.load(ctx, from)
	if err != nil {
		return nil, nil, nil, err
	}
	args, found, err := b.choose(ctx, f)
	if err != nil {
		b.close()
		return nil, nil, nil, err
	}
	return b, args, found, nil
}

// Search returns the entries that the filters select.
func (c Client) Search(ctx context.Context, call provider.Call, from Source, f Filter) (Found, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return Found{}, err
	}
	b, _, found, err := c.selected(ctx, from, f)
	if err != nil {
		return Found{}, err
	}
	defer b.close()
	return Found{Entries: found, Total: len(b.entries)}, nil
}

// Count is the number of entries with one tag or one date.
type Count struct {
	Name    string
	Entries int
}

var (
	tagLine  = regexp.MustCompile(`^(\S+) *: ([0-9]+)$`)
	dateLine = regexp.MustCompile(`^([0-9]{4,}-[0-9]{2}-[0-9]{2}), ([0-9]+)$`)
)

// Tags counts the selected entries of each tag.
func (c Client) Tags(ctx context.Context, call provider.Call, from Source, f Filter) ([]Count, error) {
	return c.count(ctx, call, from, f, tagLine, func(e Entry) []string { return e.Tags }, "--tags")
}

// Dates counts the selected entries of each date.
func (c Client) Dates(ctx context.Context, call provider.Call, from Source, f Filter) ([]Count, error) {
	return c.count(ctx, call, from, f, dateLine, func(e Entry) []string { return []string{e.Date} }, "--format", "dates")
}

// count parses a table of jrnl and compares its sum with the selected entries.
func (c Client) count(ctx context.Context, call provider.Call, from Source, f Filter, line *regexp.Regexp, names func(Entry) []string, mode ...string) ([]Count, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return nil, err
	}
	b, args, found, err := c.selected(ctx, from, f)
	if err != nil {
		return nil, err
	}
	defer b.close()
	ended, err := b.run(ctx, b.config, append(args, mode...)...)
	if err != nil {
		return nil, err
	}
	want := 0
	for _, e := range found {
		want += len(names(e))
	}
	counts := []Count{}
	text := strings.TrimRight(ended.stdout, "\n")
	if none(ended) || text == "[No tags found in journal.]" {
		text = ""
	}
	for row := range strings.Lines(text) {
		match := line.FindStringSubmatch(strings.TrimRight(row, "\n"))
		if match == nil {
			return nil, errShape
		}
		number, err := strconv.Atoi(match[2])
		if err != nil {
			return nil, errShape
		}
		want -= number
		counts = append(counts, Count{Name: match[1], Entries: number})
	}
	if want != 0 {
		return nil, errShape
	}
	// jrnl orders tags by count. Equal counts get a stable order here.
	slices.SortStableFunc(counts, func(a, b Count) int {
		if _, err := time.Parse(time.DateOnly, a.Name); err == nil || a.Entries == b.Entries {
			return strings.Compare(a.Name, b.Name)
		}
		return b.Entries - a.Entries
	})
	return counts, nil
}

// Journals lists the journals of a config, as jrnl reads them.
func (c Client) Journals(ctx context.Context, call provider.Call, config string) ([]Journal, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return nil, err
	}
	found, err := readConfig(config)
	if err != nil {
		return nil, err
	}
	s, err := c.session(config)
	if err != nil {
		return nil, err
	}
	defer s.close()
	named := map[string]any{}
	for _, j := range found {
		named[j.Name] = j.raw
	}
	private, err := s.config("list", found[0].settings, named)
	if err != nil {
		return nil, err
	}
	ended, err := s.run(ctx, private, "--list", "--format", "json")
	if err != nil {
		return nil, err
	}
	var parsed struct{ Journals map[string]any }
	if json.Unmarshal([]byte(ended.stdout), &parsed) != nil || !sameJSON(parsed.Journals, named) {
		return nil, errShape
	}
	return found, nil
}

func sameJSON(got, want any) bool {
	text, err := json.Marshal(want)
	var plain any
	return err == nil && json.Unmarshal(text, &plain) == nil && reflect.DeepEqual(got, plain)
}
