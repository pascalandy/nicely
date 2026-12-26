package client

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// maxDays bounds aggregate, which makes one report for each day.
const maxDays = 3660

// open takes a private copy of the data folder for a call that only reads.
func (c Client) open(ctx context.Context, call provider.Call, data string) (*session, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return nil, err
	}
	folder, err := Folder(data)
	if err != nil {
		return nil, err
	}
	before, err := load(folder, data != "")
	if err != nil {
		return nil, err
	}
	return c.session(before, false)
}

// Status gives the running timer, or nil.
func (c Client) Status(ctx context.Context, call provider.Call, data string) (*Timer, error) {
	s, err := c.open(ctx, call, data)
	if err != nil {
		return nil, err
	}
	defer s.close()
	out, err := s.run(ctx, nil, "status")
	if err != nil {
		return nil, explain(err, s.before.folder)
	}
	want := "No project started.\n"
	if s.before.timer != nil {
		want = "Project " + s.before.timer.Project + " "
	}
	if !strings.HasPrefix(out, want) {
		return nil, errShape
	}
	return s.before.timer, nil
}

// Names lists each project or each tag. kind is project or tag.
func (c Client) Names(ctx context.Context, call provider.Call, data, kind string) ([]string, error) {
	s, err := c.open(ctx, call, data)
	if err != nil {
		return nil, err
	}
	defer s.close()
	out, err := s.run(ctx, nil, kind+"s")
	if err != nil {
		return nil, explain(err, s.before.folder)
	}
	names := s.before.names(kind)
	if out != lines(names) {
		return nil, errShape
	}
	return names, nil
}

func lines(list []string) string {
	var text strings.Builder
	for _, item := range list {
		text.WriteString(item + "\n")
	}
	return text.String()
}

// IDs lists the whole ID of each frame. Watson prints seven characters of each.
func (c Client) IDs(ctx context.Context, call provider.Call, data string) ([]string, error) {
	s, err := c.open(ctx, call, data)
	if err != nil {
		return nil, err
	}
	defer s.close()
	out, err := s.run(ctx, nil, "frames")
	if err != nil {
		return nil, explain(err, s.before.folder)
	}
	ids, short := []string{}, []string{}
	for _, f := range s.before.frames {
		ids, short = append(ids, f.ID), append(short, f.ID[:min(7, len(f.ID))])
	}
	if out != lines(short) {
		return nil, errShape
	}
	return ids, nil
}

// Query selects frames for a log or a report.
type Query struct {
	Data, From, To, Period                     string
	Projects, Tags, IgnoreProjects, IgnoreTags []string
	Current, CSV                               bool
}

func (q Query) arguments(verb string) ([]string, error) {
	args := []string{verb, "--no-current"}
	if q.Current {
		args[1] = "--current"
	}
	if q.Period != "" {
		args = append(args, "--"+q.Period)
	} else {
		now := time.Now()
		from, to := now.AddDate(0, 0, -7).Format(time.DateOnly), now.Format(time.DateOnly)
		if q.From != "" {
			from = q.From
		}
		if q.To != "" {
			to = q.To
		}
		first, err := day(from)
		if err != nil {
			return nil, err
		}
		last, err := day(to)
		if err != nil {
			return nil, err
		}
		if first.After(last) {
			return nil, &UsageError{Field: "range", Detail: from + " is after " + to}
		}
		if verb == "aggregate" && last.Sub(first) >= maxDays*24*time.Hour {
			return nil, &UsageError{Field: "days", Detail: from + " to " + to}
		}
		args = append(args, "--from", from, "--to", to)
	}
	for _, both := range [][2][]string{{q.Projects, q.IgnoreProjects}, {q.Tags, q.IgnoreTags}} {
		for _, name := range both[0] {
			if slices.Contains(both[1], name) {
				return nil, &UsageError{Field: "ignore", Detail: name}
			}
		}
	}
	for _, list := range []struct {
		flag  string
		names []string
	}{{"--project=", q.Projects}, {"--tag=", q.Tags}, {"--ignore-project=", q.IgnoreProjects}, {"--ignore-tag=", q.IgnoreTags}} {
		for _, name := range list.names {
			args = append(args, list.flag+name)
		}
	}
	return args, nil
}

// ask runs a query as JSON, and once more as CSV when the caller wants it. rows gives the CSV rows that the JSON answer needs.
func (c Client) ask(ctx context.Context, call provider.Call, q Query, verb string, decode func([]byte) (rows int, good bool)) (string, error) {
	args, err := q.arguments(verb)
	if err != nil {
		return "", err
	}
	env, err := zone()
	if err != nil {
		return "", err
	}
	s, err := c.open(ctx, call, q.Data)
	if err != nil {
		return "", err
	}
	defer s.close()
	out, err := s.run(ctx, env, append(slices.Clone(args), "--json")...)
	if err != nil {
		return "", explain(err, s.before.folder)
	}
	rows, good := decode([]byte(out))
	if !good {
		return "", errShape
	}
	if !q.CSV {
		return "", nil
	}
	if out, err = s.run(ctx, env, append(args, "--csv")...); err != nil {
		return "", explain(err, s.before.folder)
	}
	out = strings.TrimSuffix(out, "\n")
	table, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil || len(table) != rows && len(table) != rows+1 || rows > 0 && len(table) == rows {
		return "", errShape
	}
	return out, nil
}

// Log is the list of selected frames.
type Log struct {
	Frames  []Frame
	Seconds int64
	CSV     string
}

// Log lists the frames that lie inside the range.
func (c Client) Log(ctx context.Context, call provider.Call, q Query) (Log, error) {
	found := Log{Frames: []Frame{}}
	var err error
	found.CSV, err = c.ask(ctx, call, q, "log", func(raw []byte) (int, bool) {
		var list []struct {
			ID, Project *string
			Start, Stop *time.Time
			Tags        *[]string
		}
		if json.Unmarshal(raw, &list) != nil || list == nil {
			return 0, false
		}
		for _, r := range list {
			if r.ID == nil || r.Project == nil || r.Start == nil || r.Stop == nil || r.Tags == nil {
				return 0, false
			}
			f := Frame{ID: *r.ID, Project: *r.Project, Tags: append([]string{}, *r.Tags...), From: r.Start.Unix(), To: r.Stop.Unix()}
			f.Start, f.Stop, f.Seconds = stamp(f.From), stamp(f.To), f.To-f.From
			found.Frames, found.Seconds = append(found.Frames, f), found.Seconds+f.Seconds
		}
		return len(list), true
	})
	return found, err
}

// Share is the time of one tag.
type Share struct {
	Name    string `json:"name"`
	Seconds int64  `json:"seconds"`
}

// Project is the time of one project, with the time of each tag.
type Project struct {
	Name    string  `json:"name"`
	Seconds int64   `json:"seconds"`
	Tags    []Share `json:"tags"`
}

// Report is the time inside one range.
type Report struct {
	From     string    `json:"from"`
	To       string    `json:"to"`
	Seconds  int64     `json:"seconds"`
	Projects []Project `json:"projects"`
}

type rawShare struct {
	Name *string
	Time *float64
	Tags *[]rawShare
}

type rawReport struct {
	Projects *[]rawShare
	Time     *float64
	Timespan *struct{ From, To *time.Time }
}

func whole(seconds float64) int64 { return int64(math.Round(seconds)) }

// report checks one report and counts the rows that its CSV form needs.
func (r rawReport) report() (Report, int, bool) {
	if r.Projects == nil || r.Time == nil || r.Timespan == nil || r.Timespan.From == nil || r.Timespan.To == nil {
		return Report{}, 0, false
	}
	found := Report{
		From: r.Timespan.From.Format(time.DateOnly), To: r.Timespan.To.Format(time.DateOnly), Seconds: whole(*r.Time), Projects: []Project{},
	}
	rows := 0
	for _, p := range *r.Projects {
		if p.Name == nil || p.Time == nil || p.Tags == nil {
			return Report{}, 0, false
		}
		one := Project{Name: *p.Name, Seconds: whole(*p.Time), Tags: []Share{}}
		for _, t := range *p.Tags {
			if t.Name == nil || t.Time == nil {
				return Report{}, 0, false
			}
			one.Tags = append(one.Tags, Share{Name: *t.Name, Seconds: whole(*t.Time)})
		}
		found.Projects, rows = append(found.Projects, one), rows+1+len(one.Tags)
	}
	return found, rows, true
}

// Report sums the time of each project and tag. It counts the part of a frame that lies inside the range.
func (c Client) Report(ctx context.Context, call provider.Call, q Query) (Report, string, error) {
	var found Report
	text, err := c.ask(ctx, call, q, "report", func(raw []byte) (rows int, good bool) {
		var r rawReport
		if json.Unmarshal(raw, &r) != nil {
			return 0, false
		}
		found, rows, good = r.report()
		return rows, good
	})
	return found, text, err
}

// Aggregate gives one report for each day of the range.
func (c Client) Aggregate(ctx context.Context, call provider.Call, q Query) ([]Report, string, error) {
	days := []Report{}
	text, err := c.ask(ctx, call, q, "aggregate", func(raw []byte) (int, bool) {
		var list []rawReport
		if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
			return 0, false
		}
		total := 0
		for _, r := range list {
			one, rows, good := r.report()
			if !good || one.From != one.To {
				return 0, false
			}
			days, total = append(days, one), total+rows
		}
		return total, true
	})
	return days, text, err
}
