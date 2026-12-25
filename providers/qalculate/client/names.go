package client

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Item is one function, unit, variable, or prefix. Title is empty in a list without a search term.
type Item struct {
	Names []string
	Title string
}

// Lists that List prints.
const (
	Everything = "-l"
	Functions  = "--list-functions"
	Units      = "--list-units"
	Variables  = "--list-variables"
	Prefixes   = "--list-prefixes"
)

func checkName(field, text string) error {
	if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "-") || strings.ContainsFunc(text, unicode.IsControl) {
		return &UsageError{Field: field, Detail: provider.Display(text) + " is no name"}
	}
	return nil
}

// List returns the items of one list. An empty term gives the whole list, except for Everything.
func (c Client) List(ctx context.Context, call provider.Call, list, term string) ([]Item, error) {
	args := []string{list}
	if term != "" || list == Everything {
		if err := checkName("term", term); err != nil {
			return nil, err
		}
		args = append(args, term)
	}
	s, err := c.open(ctx, call, spareTime)
	if err != nil {
		return nil, err
	}
	defer s.close()
	output, exit, err := s.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, drift("exit %d from a list", exit)
	}
	return parseList(output)
}

var titled = regexp.MustCompile(`^(.+?) \((.+)\)$`)

func parseList(output string) ([]Item, error) {
	items := []Item{}
	for _, line := range lines(output) {
		if line == nothingListed && len(items) == 0 || strings.HasPrefix(line, listEnd) {
			return items, nil
		}
		for _, cell := range strings.Split(line, "\t") {
			if cell = strings.TrimSpace(cell); cell == "" {
				continue
			}
			item := Item{}
			if match := titled.FindStringSubmatch(cell); match != nil {
				cell, item.Title = match[1], match[2]
			}
			item.Names = strings.Split(cell, " / ")
			items = append(items, item)
		}
	}
	return nil, drift("no end in a list")
}

// Entry describes one meaning of a name.
type Entry struct {
	Kind, Title, Text string
}

var heading = regexp.MustCompile(`^(Function|Unit|Variable|Prefix)(?::\s*(.*))?$`)

// Info describes each function, unit, variable, and prefix with this exact name.
func (c Client) Info(ctx context.Context, call provider.Call, name string) ([]Entry, error) {
	if err := checkName("name", name); err != nil {
		return nil, err
	}
	s, err := c.open(ctx, call, spareTime)
	if err != nil {
		return nil, err
	}
	defer s.close()
	script, err := s.write("script", "info "+name+"\n")
	if err != nil {
		return nil, err
	}
	output, exit, err := s.run(ctx, "-f", script)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, drift("exit %d from info", exit)
	}
	if strings.TrimSpace(output) == unknownName {
		return nil, refuse(CodeNameNotFound, name, 0)
	}
	return parseInfo(output)
}

func parseInfo(output string) ([]Entry, error) {
	var entries []Entry
	for _, line := range lines(output) {
		if match := heading.FindStringSubmatch(line); match != nil {
			entries = append(entries, Entry{Kind: strings.ToLower(match[1]), Title: match[2]})
			continue
		}
		if len(entries) == 0 {
			if line != "" {
				return nil, drift("no heading in info")
			}
			continue
		}
		entries[len(entries)-1].Text += line + "\n"
	}
	if len(entries) == 0 {
		return nil, drift("an empty info")
	}
	for i := range entries {
		entries[i].Text = strings.TrimSpace(entries[i].Text)
	}
	return entries, nil
}
