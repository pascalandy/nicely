package client

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

var (
	reportRow = regexp.MustCompile(`^(\S+) +(\S.*)$`)
	reportEnd = regexp.MustCompile(`^\d+ reports?$`)
	columnRow = regexp.MustCompile(`^(\S+) +(\S+) +(Modifiable|Read Only) `)
	colorRow  = regexp.MustCompile(`^(color(?:\.\S+)?)(?: +(\S.*?))? *$`)
	ansiStart = regexp.MustCompile(`^\s*\x1b\[([0-9;]+)m`)
	scanned   = regexp.MustCompile(`Scanned (\d+) tasks? for broken references`)
)

// Reports lists the reports, also those of the config.
func (c Client) Reports(ctx context.Context, call provider.Call, p Place) ([]Row, error) {
	out, err := c.text(ctx, call, p, "reports")
	if err != nil {
		return nil, err
	}
	list, err := body(out, "Report")
	if err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, line := range list {
		if reportEnd.MatchString(line) {
			continue
		}
		m := reportRow.FindStringSubmatch(line)
		if m == nil {
			return nil, errShape
		}
		rows = append(rows, Row{"name": m[1], "description": strings.TrimSpace(m[2])})
	}
	return rows, nil
}

// Columns lists the attributes whose name contains part.
func (c Client) Columns(ctx context.Context, call provider.Call, p Place, part string) ([]Row, error) {
	out, err := c.text(ctx, call, p, "columns")
	if err != nil {
		return nil, err
	}
	list, err := body(out, "Columns")
	if err != nil {
		return nil, err
	}
	rows, seen := []Row{}, 0
	for _, line := range list {
		m := columnRow.FindStringSubmatch(line)
		if m == nil || m[1] == "<uda>" {
			continue
		}
		seen++
		if strings.Contains(m[1], part) {
			rows = append(rows, Row{"name": m[1], "type": m[2], "modifiable": m[3] == "Modifiable"})
		}
	}
	if seen == 0 {
		return nil, errShape
	}
	return rows, nil
}

// UDAs lists the attributes that the config defines, with the number of tasks that use each one.
func (c Client) UDAs(ctx context.Context, call provider.Call, p Place) ([]Row, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return nil, err
	}
	names, err := c.text(ctx, call, p, "_udas")
	if err != nil {
		return nil, err
	}
	all, err := c.settings(ctx, call, p)
	if err != nil {
		return nil, err
	}
	out, err := c.read(ctx, call, p, "udas")
	if err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, name := range lines(names) {
		used := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + ` .*? (\d+) *$`).FindStringSubmatch(out)
		if used == nil {
			return nil, errShape
		}
		get := func(key string) string { return lookup(all, "uda."+name+"."+key) }
		rows = append(rows, Row{"name": name, "type": get("type"), "label": get("label"), "values": get("values"), "default": get("default"), "tasks": integer(used[1])})
	}
	return rows, nil
}

// Colors lists the color rules in use.
func (c Client) Colors(ctx context.Context, call provider.Call, p Place) ([]Row, error) {
	out, err := c.text(ctx, call, p, "rc.color=1", "rc._forcecolor=1", "colors", "legend")
	if err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, line := range lines(out) {
		if m := colorRow.FindStringSubmatch(line); m != nil {
			rows = append(rows, Row{"name": m[1], "definition": m[2]})
		}
	}
	if len(rows) == 0 {
		return nil, errShape
	}
	return rows, nil
}

var colorWords = regexp.MustCompile(`^[a-z0-9]+(?: [a-z0-9]+)*$`)

// ColorSample gives the terminal codes of one color definition.
func (c Client) ColorSample(ctx context.Context, call provider.Call, p Place, sample string) (string, error) {
	if !colorWords.MatchString(sample) || slices.Contains([]string{"legend"}, sample) {
		return "", invalid("color", "%s", sample)
	}
	out, err := c.raw(ctx, call, p, append([]string{"rc.color=1", "rc._forcecolor=1", "colors"}, strings.Fields(sample)...)...)
	if err != nil {
		return "", err
	}
	list := lines(out)
	if len(list) == 0 {
		return "", errShape
	}
	m := ansiStart.FindStringSubmatch(list[len(list)-1])
	if m == nil {
		return "", errShape
	}
	return m[1], nil
}

// Palette draws every color that task supports.
func (c Client) Palette(ctx context.Context, call provider.Call, p Place) ([]string, error) {
	out, err := c.raw(ctx, call, p, "rc.color=1", "rc._forcecolor=1", "colors")
	if err == nil && !strings.Contains(out, "Gray ramp") {
		err = errShape
	}
	return lines(out), err
}

// Health is the scan of the data that diagnostics makes.
type Health struct {
	Scanned int      `json:"scanned"`
	Broken  int      `json:"broken"`
	Details []string `json:"details"`
	Valid   bool     `json:"valid"`
}

// Check looks for a reference to a task that no longer exists.
func (c Client) Check(ctx context.Context, call provider.Call, p Place) (Health, error) {
	p, err := c.open(ctx, call, p)
	if err != nil {
		return Health{}, err
	}
	out, err := c.read(ctx, call, p, "diagnostics")
	if err != nil {
		return Health{}, err
	}
	at := scanned.FindStringSubmatchIndex(out)
	if at == nil {
		return Health{}, errShape
	}
	h := Health{Scanned: integer(out[at[2]:at[3]]), Details: []string{}}
	_, rest, _ := strings.Cut(out[at[1]:], "\n")
	clean := false
	for _, line := range lines(rest) {
		if line = strings.TrimSpace(line); line == "No broken references found" {
			clean = true
		} else {
			h.Details = append(h.Details, line)
		}
	}
	h.Broken, h.Valid = len(h.Details), clean
	if clean == (h.Broken > 0) {
		return Health{}, errShape
	}
	return h, nil
}
