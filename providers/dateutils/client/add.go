package client

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Item is one line of a file and its result. A skipped line has no result.
type Item struct {
	Line          int
	Input, Result string
	Skipped       bool
}

// Sums holds the results of a file. Adjusted tells that dateadd moved a date that does not exist.
type Sums struct {
	Items    []Item
	Adjusted bool
}

// command returns the arguments of a sum, with the words of the call after the options.
func (s *session) command(words ...string) []string {
	args := append(s.options.reading(s.options.InputFormats, end), s.options.writing()...)
	return append(append(args, "--"), words...)
}

// one reads the date of the caller.
func (s *session) one(date string) (string, value, error) {
	spelled, ok := s.options.spell(date, time.Now())
	if !ok || hasControl(date) {
		return "", value{}, refuse(CodeInvalidDate, date, 0)
	}
	values, err := s.understand([]string{spelled})
	if err != nil {
		return "", value{}, err
	}
	if values[0] == nil {
		return "", value{}, refuse(CodeInvalidDate, date, 0)
	}
	return spelled, *values[0], nil
}

// Add adds a duration to one date, time, or date and time.
func (c Client) Add(ctx context.Context, call provider.Call, date, duration string, o Options) (result string, adjusted bool, err error) {
	s, err := c.open(ctx, call, o)
	if err != nil {
		return "", false, err
	}
	d, err := ParseDuration(duration, 0)
	if err != nil {
		return "", false, err
	}
	spelled, v, err := s.one(date)
	if err != nil {
		return "", false, err
	}
	if err := s.fitsWhole(&v, d, date, 0); err != nil {
		return "", false, err
	}
	return s.single(s.command(append([]string{spelled}, d.words()...)...), v)
}

// AddList adds one duration to each date of a file.
func (c Client) AddList(ctx context.Context, call provider.Call, path, duration string, skipInvalid bool, o Options) (Sums, error) {
	s, err := c.open(ctx, call, o)
	if err != nil {
		return Sums{}, err
	}
	d, err := ParseDuration(duration, 0)
	if err != nil {
		return Sums{}, err
	}
	lines, err := o.readLines(path)
	if err != nil {
		return Sums{}, err
	}
	items, now := make([]Item, len(lines)), time.Now()
	var spelled []string
	var sent []int
	for i, text := range lines {
		items[i] = Item{Line: i + 1, Input: text, Skipped: true}
		if word, ok := o.spell(text, now); ok {
			spelled, sent = append(spelled, word), append(sent, i)
		}
	}
	values, err := s.understand(spelled)
	if err != nil {
		return Sums{}, err
	}
	var kept []string
	var keptValues []value
	for i, v := range values {
		if v == nil {
			continue
		}
		item := &items[sent[i]]
		if err := s.fitsWhole(v, d, item.Input, item.Line); err != nil {
			return Sums{}, err
		}
		item.Skipped = false
		kept, keptValues = append(kept, spelled[i]), append(keptValues, *v)
	}
	if !skipInvalid {
		for _, item := range items {
			if item.Skipped {
				return Sums{}, refuse(CodeInvalidDate, item.Input, item.Line)
			}
		}
	}
	if len(kept) == 0 && o.zoned() {
		// No sum will run to check the zone names. Probe them without the caller's input format.
		zones := Options{Zone: o.Zone, FromZone: o.FromZone}
		args := append(zones.reading(nil, ""), zones.writing()...)
		if _, _, err := s.run("", append(args, "--", "2000-01-01T12:00:00", "+0d")...); err != nil {
			return Sums{}, err
		}
	}
	results, adjusted, err := s.sums(kept, keptValues, func(line string) []string { return s.command(append([]string{line}, d.words()...)...) }, s.command(d.words()...))
	if err != nil {
		return Sums{}, err
	}
	for i := range items {
		if !items[i].Skipped {
			items[i].Result, results = results[0], results[1:]
		}
	}
	return Sums{Items: items, Adjusted: adjusted}, nil
}

// AddDurations adds each duration of a file to one date.
func (c Client) AddDurations(ctx context.Context, call provider.Call, date, path string, o Options) (Sums, error) {
	s, err := c.open(ctx, call, o)
	if err != nil {
		return Sums{}, err
	}
	spelled, v, err := s.one(date)
	if err != nil {
		return Sums{}, err
	}
	lines, err := o.readLines(path)
	if err != nil {
		return Sums{}, err
	}
	words := make([]string, len(lines))
	values := slices.Repeat([]value{v}, len(lines))
	for i, text := range lines {
		d, err := ParseDuration(text, i+1)
		if err != nil {
			return Sums{}, err
		}
		if err := s.fitsWhole(&values[i], d, text, i+1); err != nil {
			return Sums{}, err
		}
		words[i] = strings.Join(d.words(), " ")
	}
	results, adjusted, err := s.sums(words, values, func(line string) []string { return s.command(append([]string{spelled}, strings.Fields(line)...)...) }, s.command(spelled))
	if err != nil {
		return Sums{}, err
	}
	items := make([]Item, len(lines))
	for i, text := range lines {
		items[i] = Item{Line: i + 1, Input: text, Result: results[i]}
	}
	return Sums{Items: items, Adjusted: adjusted}, nil
}
