package client

import (
	"context"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is one line of a list, such as a color and its values.
type Entry struct{ Name, Detail string }

// listForms reads a line of each list. A line that continues another one, a header, or a legend fits none.
var listForms = map[string]*regexp.Regexp{
	"color":    regexp.MustCompile(`^(\S+)\s+([0-9]+,\s*[0-9]+,\s*[0-9]+)\s`),
	"format":   regexp.MustCompile(`^\s*(\S+) [SPU]  ([r-][w-][+-]  .*)$`),
	"resource": regexp.MustCompile(`^\s*([A-Z][a-z]+):\s+(.+) \([A-Z_]+\)$`),
	"module":   regexp.MustCompile(`^(\S+)\s+([A-Z0-9_]+)$`),
	"magic":    regexp.MustCompile(`^([A-Z0-9]+)\s+(\S.*)$`),
	"delegate": regexp.MustCompile(`^\s*([a-z0-9:-]+\s*<?=>?\s*[a-z0-9:-]*)\s+"([^"]*)"`),
}

// List gives what this installation of gm knows. gm can name a missing module on stderr, and still print the list.
func (c Client) List(ctx context.Context, call provider.Call, kind string) ([]Entry, error) {
	form := listForms[kind]
	if form == nil {
		return nil, invalid("kind", "unknown list")
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, err
	}
	defer done()
	ended, err := s.run("convert", "-list", kind)
	if err != nil {
		return nil, err
	}
	_, body, found := strings.Cut(string(ended.Stdout), "-----\n")
	if ended.Exit != 0 || !found {
		return nil, drift("list")
	}
	var all []Entry
	for line := range strings.Lines(body) {
		if parts := form.FindStringSubmatch(strings.TrimRight(line, " \r\n")); parts != nil {
			all = append(all, Entry{strings.Join(strings.Fields(parts[1]), " "), strings.Join(strings.Fields(parts[2]), " ")})
		}
	}
	if len(all) == 0 {
		return nil, drift("list")
	}
	return all, nil
}
