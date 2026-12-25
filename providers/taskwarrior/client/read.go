package client

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Tasks is the answer of a command that lists tasks. Total counts the tasks before a limit.
type Tasks struct {
	Count int    `json:"count"`
	Total int    `json:"total"`
	Tasks []Task `json:"tasks"`
}

func listed(list []Task, limit int) Tasks {
	total := len(list)
	if limit > 0 && total > limit {
		list = list[:limit]
	}
	return Tasks{Count: len(list), Total: total, Tasks: list}
}

// Export gives every task of a filter, whatever its status.
func (c Client) Export(ctx context.Context, call provider.Call, p Place, words []string, limit int) (Tasks, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return Tasks{}, err
	}
	list, err := c.tasks(ctx, call, p, words, false)
	return listed(list, limit), err
}

var (
	reportName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	pageLimit  = regexp.MustCompile(`(?:^|\s)limit:\S+`)
)

// Report gives the tasks of one report, with its filter, its order, and the active context.
// The page limit of a report would cut the answer in silence, so only the limit of the caller applies.
func (c Client) Report(ctx context.Context, call provider.Call, p Place, name string, words []string, limit int) (Tasks, error) {
	if !reportName.MatchString(name) {
		return Tasks{}, invalid("report", "%s", name)
	}
	p, err := c.open(ctx, call, p)
	if err != nil {
		return Tasks{}, err
	}
	columns, err := c.value(ctx, call, p, "rc.report."+name+".columns")
	if err != nil {
		return Tasks{}, err
	}
	if columns == "" {
		return Tasks{}, invalid("report", "%s", name)
	}
	if err := c.checkWords(ctx, call, p, words); err != nil {
		return Tasks{}, err
	}
	filter, err := c.value(ctx, call, p, "rc.report."+name+".filter")
	if err != nil {
		return Tasks{}, err
	}
	// The filter of a report can hold an or, so it stays one unit beside the other parts.
	if filter = strings.TrimSpace(pageLimit.ReplaceAllString(filter, "")); filter != "" {
		filter = "( " + filter + " )"
	}
	if len(words) > 0 {
		filter = strings.TrimSpace(filter + " ( " + expression(words) + " )")
	}
	scoped, err := c.value(ctx, call, p, "rc.report."+name+".context")
	if err != nil {
		return Tasks{}, err
	}
	if !direct(words) && (scoped == "" || on(scoped)) {
		active, err := c.active(ctx, call, p)
		if err != nil {
			return Tasks{}, err
		}
		filter = strings.TrimSpace(active + " " + filter)
	}
	list, err := c.export(ctx, call, p, "rc.report."+name+".filter="+filter, "export", name)
	return listed(list, limit), err
}

func (c Client) value(ctx context.Context, call provider.Call, p Place, name string) (string, error) {
	out, err := c.text(ctx, call, p, "_get", name)
	return strings.TrimSpace(out), err
}

// filtered runs a command that takes its filter after its own name. task then never reads a word as a command.
func (c Client) filtered(ctx context.Context, call provider.Call, p Place, words []string, args ...string) (string, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return "", err
	}
	if err := c.checkWords(ctx, call, p, words); err != nil {
		return "", err
	}
	out, err := c.read(ctx, call, p, append(args, words...)...)
	if errors.Is(err, errEmpty) {
		return "", nil
	}
	return out, err
}

// Count counts the tasks of a filter in the active context.
func (c Client) Count(ctx context.Context, call provider.Call, p Place, words []string) (int, error) {
	out, err := c.filtered(ctx, call, p, words, "count")
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, errShape
	}
	return n, nil
}

// IDs opens the ranges that task prints, such as 1-3 5.
func (c Client) IDs(ctx context.Context, call provider.Call, p Place, words []string) ([]int, error) {
	out, err := c.filtered(ctx, call, p, words, "ids")
	if err != nil {
		return nil, err
	}
	ids := []int{}
	for _, part := range strings.Fields(out) {
		first, last, ranged := strings.Cut(part, "-")
		if !ranged {
			last = first
		}
		from, errFrom := strconv.Atoi(first)
		to, errTo := strconv.Atoi(last)
		if errFrom != nil || errTo != nil || from < 1 || to < from || to-from > answerLimit {
			return nil, errShape
		}
		for n := from; n <= to; n++ {
			ids = append(ids, n)
		}
	}
	return ids, nil
}

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// UUIDs gives the UUID of each task of a filter, whatever its status.
func (c Client) UUIDs(ctx context.Context, call provider.Call, p Place, words []string) ([]string, error) {
	out, err := c.filtered(ctx, call, p, words, "uuids")
	list := strings.Fields(out)
	for _, id := range list {
		if !uuidShape.MatchString(id) {
			return nil, errShape
		}
	}
	return append([]string{}, list...), err
}

// Values gives each distinct value of one attribute. task ignores a filter after _unique, so the filter resolves to UUIDs first.
func (c Client) Values(ctx context.Context, call provider.Call, p Place, name string, words []string) ([]string, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return nil, err
	}
	known, err := c.columns(ctx, call, p)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(known, name) {
		return nil, invalid("attribute", "%s", name)
	}
	var ids []string
	if len(words) > 0 {
		list, err := c.tasks(ctx, call, p, words, false)
		if err != nil || len(list) == 0 {
			return []string{}, err
		}
		ids = uuids(list)
	}
	out, err := c.read(ctx, call, p, append(ids, "_unique", name)...)
	if errors.Is(err, errEmpty) {
		err = nil
	}
	return lines(out), err
}

// lines gives each line that is not empty.
func lines(out string) []string {
	list := []string{}
	for line := range strings.Lines(out) {
		if line = strings.TrimRight(line, " \r\n"); line != "" {
			list = append(list, line)
		}
	}
	return list
}

var reference = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(?:\.[A-Za-z0-9_-]+)+$`)

// datePart lists what task can read from a date.
var datePart = []string{"year", "month", "day", "week", "weekday", "julian", "hour", "minute", "second"}

// Value is one value of a task, of the config, or of the system.
type Value struct {
	Found  bool     `json:"found"`
	Value  string   `json:"value"`
	Number *float64 `json:"number,omitempty"`
}

// Get reads one reference. task answers 1969 for the year of a date that is absent, so the date itself is read first.
func (c Client) Get(ctx context.Context, call provider.Call, p Place, name string) (Value, error) {
	if !reference.MatchString(name) {
		return Value{}, invalid("reference", "%s", name)
	}
	if secret.MatchString(name) {
		return Value{}, invalid("secret", "%s", name)
	}
	parts := strings.Split(name, ".")
	if parts[0] != "rc" && parts[0] != "tw" && parts[0] != "system" {
		var err error
		if p, err = c.open(ctx, call, p); err != nil {
			return Value{}, err
		}
		if len(parts) > 2 && slices.Contains(datePart, parts[2]) {
			whole, err := c.value(ctx, call, p, parts[0]+"."+parts[1])
			if err != nil || whole == "" {
				return Value{}, err
			}
		}
	}
	out, err := c.value(ctx, call, p, name)
	return Value{Found: out != "", Value: out, Number: number(out)}, err
}

func number(s string) *float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || !regexp.MustCompile(`^-?[0-9.]+(?:e[+-]?[0-9]+)?$`).MatchString(s) {
		return nil
	}
	return &n
}

// Calculate evaluates one expression, such as a sum or a date.
func (c Client) Calculate(ctx context.Context, call provider.Call, p Place, text string) (Value, error) {
	if override.MatchString(text) || strings.TrimSpace(text) == "" {
		return Value{}, invalid("expression", "%s", text)
	}
	if leaks(text) {
		return Value{}, invalid("secret", "%s", text)
	}
	out, err := c.text(ctx, call, p, "calc", "--", text)
	out = strings.TrimSpace(out)
	if err == nil && out == "" {
		err = errShape
	}
	return Value{Found: true, Value: out, Number: number(out)}, err
}

// Journal is one dated entry of the history of a task.
type Journal struct {
	Date    string   `json:"date"`
	Changes []string `json:"changes"`
}

// Details is one task with its history.
type Details struct {
	Count   int       `json:"count"`
	Task    Task      `json:"task"`
	Journal []Journal `json:"journal"`
}

var (
	journalHead  = regexp.MustCompile(`(?m)^Date +Modification *$`)
	journalEntry = regexp.MustCompile(`^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d) (.*)$`)
)

// Details needs a filter that finds exactly one task.
func (c Client) Details(ctx context.Context, call provider.Call, p Place, words []string) (Details, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return Details{}, err
	}
	list, err := c.tasks(ctx, call, p, words, false)
	switch {
	case err != nil:
		return Details{}, err
	case len(list) == 0:
		return Details{}, fail(CodeNoMatch, "no_match", expression(words))
	case len(list) > 1:
		return Details{}, invalid("single", "%d", len(list))
	}
	out, err := c.read(ctx, call, p, "rc.journal.info=1", "rc.dateformat.info=Y-M-D H:N:S", list[0].text("uuid"), "information")
	if err != nil {
		return Details{}, err
	}
	d := Details{Task: list[0], Journal: []Journal{}}
	heads := journalHead.FindAllStringIndex(out, -1)
	if heads == nil {
		return Details{}, errShape
	}
	for _, line := range lines(out[heads[len(heads)-1][1]:]) {
		m := journalEntry.FindStringSubmatch(line)
		switch {
		case m != nil:
			d.Journal = append(d.Journal, Journal{Date: m[1], Changes: []string{strings.TrimSpace(m[2])}})
		case len(d.Journal) > 0:
			last := &d.Journal[len(d.Journal)-1]
			last.Changes = append(last.Changes, strings.TrimSpace(line))
		case !strings.HasPrefix(line, "---"):
			return Details{}, errShape
		}
	}
	d.Count = len(d.Journal)
	return d, nil
}
