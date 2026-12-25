package client

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Row is one row of a table of task.
type Row map[string]any

// body gives the rows of a table, without its header and its dashes.
func body(out string, header string) ([]string, error) {
	list := lines(out)
	if len(list) == 0 {
		return nil, nil
	}
	if !strings.HasPrefix(list[0], header) {
		return nil, errShape
	}
	list = list[1:]
	if len(list) > 0 && strings.HasPrefix(list[0], "---") {
		list = list[1:]
	}
	return list, nil
}

// nested gives the full name of a project. task indents a child by two spaces and prints only its last part.
type nested struct{ parents []string }

func (n *nested) name(text string) string {
	name := strings.TrimLeft(text, " ")
	depth := min((len(text)-len(name))/2, len(n.parents))
	n.parents = append(n.parents[:depth], name)
	return strings.Join(n.parents, ".")
}

var (
	projectRow = regexp.MustCompile(`^( *\S.*?) +(\d+)$`)
	summaryRow = regexp.MustCompile(`^( *\S.*?) +(\d+) +(?:(\S+) +)?(\d+)%`)
	totalLine  = regexp.MustCompile(`^\d+ projects?(?: \(\d+ tasks?\))?$`)
	tagRow     = regexp.MustCompile(`^(\S+) +(\d+)$`)
)

func integer(s string) int { n, _ := strconv.Atoi(s); return n }

// Projects counts the open tasks of each project.
func (c Client) Projects(ctx context.Context, call provider.Call, p Place, words []string) ([]Row, error) {
	out, err := c.filtered(ctx, call, p, words, "projects")
	return c.projectRows(out, err, projectRow, func(m []string) Row { return Row{"tasks": integer(m[2])} })
}

// Summary gives the progress of each project.
func (c Client) Summary(ctx context.Context, call provider.Call, p Place, words []string) ([]Row, error) {
	out, err := c.filtered(ctx, call, p, words, "summary")
	return c.projectRows(out, err, summaryRow, func(m []string) Row {
		return Row{"remaining": integer(m[2]), "average_age": m[3], "complete_percent": integer(m[4])}
	})
}

func (c Client) projectRows(out string, err error, shape *regexp.Regexp, row func([]string) Row) ([]Row, error) {
	if err != nil {
		return nil, err
	}
	list, err := body(out, "Project")
	rows, names := []Row{}, nested{}
	for _, line := range list {
		if totalLine.MatchString(line) {
			continue
		}
		m := shape.FindStringSubmatch(line)
		if m == nil {
			return nil, errShape
		}
		r := row(m)
		r["project"] = names.name(m[1])
		if r["project"] == "(none)" {
			r["project"] = ""
		}
		rows = append(rows, r)
	}
	return rows, err
}

// Tags counts the tasks of each tag.
func (c Client) Tags(ctx context.Context, call provider.Call, p Place, words []string) ([]Row, error) {
	out, err := c.filtered(ctx, call, p, words, "tags")
	if err != nil {
		return nil, err
	}
	return table(out, "Tag", tagRow, func(m []string) Row { return Row{"tag": m[1], "tasks": integer(m[2])} })
}

// table reads rows that all have one shape.
func table(out, header string, shape *regexp.Regexp, row func([]string) Row) ([]Row, error) {
	list, err := body(out, header)
	rows := []Row{}
	for _, line := range list {
		m := shape.FindStringSubmatch(line)
		if m == nil {
			return nil, errShape
		}
		rows = append(rows, row(m))
	}
	return rows, err
}

// counts are the numbers of stats, under the names of the answer.
var counts = map[string]string{
	"Pending": "pending", "Waiting": "waiting", "Recurring": "recurring", "Completed": "completed", "Deleted": "deleted", "Total": "total",
	"Annotations": "annotations", "Unique tags": "tags", "Projects": "projects", "Blocked tasks": "blocked", "Blocking tasks": "blocking",
	"Undo transactions": "undo_transactions", "Sync backlog transactions": "sync_backlog",
}

var statRow = regexp.MustCompile(`^(\S+(?: \S+)*)(?: {2,}(\S.*))?$`)

// Stats gives the numbers of stats. A missing one is a drift, never a zero.
func (c Client) Stats(ctx context.Context, call provider.Call, p Place, words []string) (map[string]int, error) {
	out, err := c.filtered(ctx, call, p, words, "stats")
	if err != nil {
		return nil, err
	}
	found := map[string]int{}
	for _, line := range lines(out) {
		m := statRow.FindStringSubmatch(line)
		if m == nil || counts[m[1]] == "" {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, errShape
		}
		found[counts[m[1]]] = n
	}
	if len(found) != len(counts) {
		return nil, errShape
	}
	return found, nil
}

var months = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// History counts the added, completed, and deleted tasks of each period.
func (c Client) History(ctx context.Context, call provider.Call, p Place, by string, words []string) ([]Row, error) {
	out, err := c.filtered(ctx, call, p, words, "history."+by)
	if err != nil {
		return nil, err
	}
	list, err := body(out, "Year")
	if err != nil {
		return nil, err
	}
	rows, year, month := []Row{}, 0, 0
	for _, line := range list {
		f := strings.Fields(line)
		if len(f) < 4 {
			return nil, errShape
		}
		numbers, period := make([]int, 4), f[:len(f)-4]
		for i, s := range f[len(f)-4:] {
			if numbers[i], err = strconv.Atoi(s); err != nil {
				return nil, errShape
			}
		}
		if len(period) == 1 && period[0] == "Average" {
			continue
		}
		r := Row{"added": numbers[0], "completed": numbers[1], "deleted": numbers[2], "net": numbers[3]}
		for _, s := range period {
			at := indexOf(months, s)
			switch {
			case at >= 0:
				month = at + 1
			case len(s) == 4 && integer(s) > 0:
				year = integer(s)
			case (by == "daily" || by == "weekly") && integer(s) > 0:
				r["day"] = integer(s)
			default:
				return nil, errShape
			}
		}
		if year == 0 || by != "annual" && month == 0 {
			return nil, errShape
		}
		r["year"] = year
		if by != "annual" {
			r["month"] = month
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

var sheetRow = regexp.MustCompile(`^(?:W\d+ +)?(?:(\d\S*) +([A-Z][a-z]{2}) +| +)(\d+|[0-9a-f]{8}) +(Completed|Started) +(.*)$`)

// Timesheet lists the tasks that were started or completed.
func (c Client) Timesheet(ctx context.Context, call provider.Call, p Place, words []string) ([]Row, error) {
	out, err := c.filtered(ctx, call, p, words, "timesheet")
	if err != nil {
		return nil, err
	}
	date := ""
	return table(out, "Wk", sheetRow, func(m []string) Row {
		if m[1] != "" {
			date = m[1]
		}
		return Row{"date": date, "task": m[3], "action": strings.ToLower(m[4]), "text": strings.Join(strings.Fields(m[5]), " ")}
	})
}

// Chart is a picture in text, one line per item.
type Chart struct {
	Lines []string `json:"lines"`
	Count int      `json:"count"`
}

var (
	chartMax  = regexp.MustCompile(`^ *(\d+) \|`)
	chartRow  = regexp.MustCompile(`^(?:\d{4}| {4}) `)
	monthHead = regexp.MustCompile(`[A-Z][a-z]+ \d{4}\b`)
)

// Burndown draws the pending, started, and done tasks over time. Count is the top of the scale.
func (c Client) Burndown(ctx context.Context, call provider.Call, p Place, by string, words []string) (Chart, error) {
	out, err := c.filtered(ctx, call, p, words, chartWidth, "burndown."+by)
	if err != nil {
		return Chart{}, err
	}
	chart := Chart{Lines: lines(out)}
	for _, line := range chart.Lines {
		if m := chartMax.FindStringSubmatch(line); m != nil {
			chart.Count = integer(m[1])
			return chart, nil
		}
	}
	return Chart{}, errShape
}

// Bars draws the added, completed, and deleted tasks of each period. Count is the number of periods.
func (c Client) Bars(ctx context.Context, call provider.Call, p Place, by string, words []string) (Chart, error) {
	out, err := c.filtered(ctx, call, p, words, chartWidth, "ghistory."+by)
	chart := Chart{Lines: lines(out)}
	if err != nil || len(chart.Lines) == 0 {
		return chart, err
	}
	for i, line := range chart.Lines {
		if i > 0 && chartRow.MatchString(line) {
			chart.Count++
		}
	}
	if chart.Count == 0 || !strings.HasPrefix(chart.Lines[len(chart.Lines)-1], "Legend:") {
		return Chart{}, errShape
	}
	return chart, nil
}

var calendarWord = regexp.MustCompile(`^(?:due|y|\d{1,4})$`)

// Calendar draws months. Count is the number of months.
func (c Client) Calendar(ctx context.Context, call provider.Call, p Place, words []string) (Chart, error) {
	for _, w := range words {
		if !calendarWord.MatchString(w) {
			return Chart{}, invalid("calendar", "%s", w)
		}
	}
	p, err := c.open(ctx, call, p)
	if err != nil {
		return Chart{}, err
	}
	out, err := c.read(ctx, call, p, append([]string{chartWidth, "calendar"}, words...)...)
	chart := Chart{Lines: lines(out), Count: len(monthHead.FindAllString(out, -1))}
	if err == nil && chart.Count == 0 {
		err = errShape
	}
	return chart, err
}
