package client

import (
	"context"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Entry is one line of a list, such as a color and its values. Detail can be empty.
type Entry struct{ Name, Detail string }

// listForms reads a line of each list. A line that continues another one, a header, or a legend fits none.
var listForms = map[string]*regexp.Regexp{
	"color":      regexp.MustCompile(`^(\S+)\s+([a-z]+\([0-9.,%]+\))\s`),
	"format":     regexp.MustCompile(`^\s*([A-Z0-9-]+)\*?\s+[A-Z0-9-]+\s+([r-][w-][+-].*)$`),
	"resource":   regexp.MustCompile(`^\s+([A-Z][A-Za-z ]+):\s+(\S+)$`),
	"font":       regexp.MustCompile(`^\s+Font:\s+(\S.*)()$`),
	"colorspace": word1,
	"compose":    word1,
	"filter":     word1,
	"metric":     word1,
}

// word1 reads a list that holds one name per line.
var word1 = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9-]*)()$`)

// List gives what this installation of magick knows. magick can complain on stderr about its fonts, and still print the list.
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
	ended, err := s.run("-list", kind)
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, drift("list")
	}
	var all []Entry
	for line := range strings.Lines(string(ended.Stdout)) {
		if parts := form.FindStringSubmatch(strings.TrimRight(line, "\r\n")); parts != nil {
			all = append(all, Entry{parts[1], strings.Join(strings.Fields(parts[2]), " ")})
		}
	}
	if len(all) == 0 {
		return nil, drift("list")
	}
	return all, nil
}
