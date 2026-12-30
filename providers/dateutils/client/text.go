package client

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// opened separates the names in one answer. No name holds it.
const opened = "\x02"

// Rewritten is a text whose dates moved.
// Ignored counts the values without the time or the date that a part of the duration needs.
type Rewritten struct {
	Text           string
	Dates, Ignored int
	Adjusted       bool
}

// names returns a pattern for each name specifier, using the names dateadd prints for the input locale.
// A pattern holds short and long names, because a short name can be part of a long one.
// dateadd refuses a long name for a short specifier. The text then stays as it was.
func (s *session) names() (map[string]string, error) {
	if !nameSpecs.MatchString(strings.Join(s.options.InputFormats, " ")) {
		return nil, nil
	}
	var days []string
	for i := range 12 {
		days = append(days, time.Date(2012, time.Month(i+1), 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	}
	for i := range 7 {
		days = append(days, time.Date(2012, time.January, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	}
	patterns := map[string]string{}
	for _, specs := range [][]string{{"%a", "%A"}, {"%b", "%B"}} {
		args := []string{"--format=" + strings.Join(specs, opened)}
		if s.options.FromLocale != "" {
			args = append(args, "--locale="+s.options.FromLocale)
		}
		found, _, err := s.lines(days, append(args, "--", "+0d")...)
		if err != nil {
			return nil, err
		}
		rows := make([][]string, len(found))
		for r, line := range found {
			parts := strings.Split(line, opened)
			if len(parts) != len(specs) {
				return nil, &RuntimeError{Reason: "malformed names"}
			}
			for _, part := range parts {
				if strings.TrimSpace(part) == "" {
					return nil, &RuntimeError{Reason: "malformed names"}
				}
			}
			rows[r] = parts
		}
		for i, spec := range specs {
			var names []string
			for _, parts := range rows {
				for j, name := range parts {
					if j == i {
						// Some locales have a space around a name, and dateadd wants it.
						names = append(names, regexp.QuoteMeta(name))
					}
					names = append(names, regexp.QuoteMeta(strings.TrimSpace(name)))
				}
			}
			// The longest name comes first, because one can start another.
			slices.SortStableFunc(names, func(a, b string) int { return len(b) - len(a) })
			patterns[spec] = "(?i:" + strings.Join(names, "|") + ")"
		}
	}
	return patterns, nil
}

// AddText adds a duration to each date inside a text, and keeps the rest of the text.
// The client finds the values. dateadd reads them one per line, and never sees the text around them.
func (c Client) AddText(ctx context.Context, call provider.Call, path, duration string, o Options) (Rewritten, error) {
	s, err := c.open(ctx, call, o)
	if err != nil {
		return Rewritten{}, err
	}
	d, err := ParseDuration(duration, 0)
	if err != nil {
		return Rewritten{}, err
	}
	text, err := readText(path)
	if err != nil {
		return Rewritten{}, err
	}
	iso := len(o.InputFormats) == 0
	if iso {
		s.options.InputFormats = textFormats
	}
	names, err := s.names()
	if err != nil {
		return Rewritten{}, err
	}
	places, found := newFinder(s.options.InputFormats, names, iso).all(text)
	for i := range found {
		found[i] += end
	}
	values, err := s.understand(found)
	if err != nil {
		return Rewritten{}, err
	}
	var made Rewritten
	var kept []place
	var keptValues []value
	var sent []string
	lines := strings.Split(text, "\n")
	for i, v := range values {
		if v == nil {
			continue
		}
		at := places[i]
		if err := o.fits(*v, d, lines[at.line][at.start:at.end], at.line+1); err != nil {
			return Rewritten{}, err
		}
		if o.lacks(*v, d) {
			made.Ignored++
		}
		kept, keptValues, sent = append(kept, at), append(keptValues, *v), append(sent, found[i])
	}
	results, adjusted, err := s.lines(sent, append([]string{"--sed-mode"}, s.command(d.words()...)...)...)
	if err != nil {
		return Rewritten{}, err
	}
	for i, result := range results {
		if err := s.checkResult(result, keptValues[i]); err != nil {
			return Rewritten{}, err
		}
	}
	for i := len(kept) - 1; i >= 0; i-- {
		at := kept[i]
		lines[at.line] = lines[at.line][:at.start] + results[i] + lines[at.line][at.end:]
	}
	made.Text, made.Dates, made.Adjusted = strings.Join(lines, "\n"), len(kept), adjusted
	return made, nil
}
