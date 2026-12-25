package client

import (
	"context"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is one format or one effect of the installed sox. Usable tells whether a command of the provider takes it.
type Entry struct {
	Name, Detail  string
	Usable        bool
	Aliases       []string
	Reads, Writes bool
	Encodings     []string
	// Help is the whole text of sox about the effect.
	Help string
}

var entryName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// List reads the formats or the effects of sox. A name keeps one entry.
func (c Client) List(ctx context.Context, call provider.Call, kind, name string) ([]Entry, error) {
	parse := map[string]func(string) (Entry, bool){"formats": parseFormat, "effects": parseEffect}[kind]
	if parse == nil {
		return nil, invalid("list", "unknown list")
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, err
	}
	defer done()
	const limit = 4_000_000
	p := s.program([]string{"--help-" + strings.TrimSuffix(kind, "s"), "all"})
	p.OutputLimit = limit
	ended, err := s.exec(p)
	if err != nil {
		return nil, err
	}
	var all []Entry
	for block := range strings.SplitSeq(strings.TrimSpace(string(ended.Stdout)), "\n\n") {
		e, ok := parse(strings.Trim(block, "\n"))
		if !ok || !entryName.MatchString(e.Name) {
			return nil, drift("list")
		}
		if name == "" || e.has(name) {
			all = append(all, e)
		}
	}
	if len(all) == 0 && name != "" {
		return nil, invalid("list", "sox knows no %s in its %s", name, kind)
	}
	return all, nil
}

func (e Entry) has(name string) bool {
	for _, own := range append([]string{e.Name}, e.Aliases...) {
		if own == name {
			return true
		}
	}
	return false
}

func parseEffect(block string) (Entry, bool) {
	first, _, _ := strings.Cut(block, "\n")
	name, usage, _ := strings.Cut(strings.TrimSpace(first), " ")
	return Entry{Name: name, Detail: usage, Usable: isChainEffect(name), Help: block}, isEffect(name)
}

func parseFormat(block string) (Entry, bool) {
	var e Entry
	reads := false
	for line := range strings.Lines(block) {
		line = strings.TrimRight(line, "\r\n")
		key, value, _ := strings.Cut(line, ": ")
		switch {
		case strings.HasPrefix(line, "  "):
			e.Encodings = append(e.Encodings, strings.TrimSpace(line))
		case key == "Format":
			e.Name = value
		case key == "Description":
			e.Detail = value
		case key == "Also handles":
			e.Aliases = strings.Fields(value)
		case key == "Reads":
			e.Reads, reads = value == "yes", true
		case key == "Writes:":
			e.Writes = true
		}
	}
	for _, name := range append([]string{e.Name}, e.Aliases...) {
		_, ok := pickFormat("", name)
		e.Usable = e.Usable || ok
	}
	return e, reads
}
