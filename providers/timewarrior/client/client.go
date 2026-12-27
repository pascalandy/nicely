// Package client translates validated interval operations into timew calls.
package client

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Interval struct {
	ID         int      `json:"id"`
	Start      string   `json:"start"`
	End        string   `json:"end,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Annotation string   `json:"annotation,omitempty"`
}
type Result struct {
	Intervals []Interval
	Active    bool
	Text      string
}
type Request struct {
	Job, Folder string
	Values      []string
	Write       bool
	Manifest    []byte
}

var (
	id       = regexp.MustCompile(`^@[1-9][0-9]*$`)
	duration = regexp.MustCompile(`^([0-9]+(s|sec|min|h|hr|d|day|w|week))+$`)
	ansi     = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

func date(s string) bool {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if _, err := time.Parse(layout, s); err == nil && len(s) == len(layout) {
			return true
		}
	}
	return false
}

func valid(job string, a []string) bool {
	n := len(a)
	for _, s := range a {
		if strings.TrimSpace(s) == "" || strings.HasPrefix(s, ":") || strings.HasPrefix(s, "rc.") || strings.ContainsAny(s, "\r\n\x00") {
			return false
		}
	}
	switch job {
	case "get", "tags", "undo", "cancel":
		return n == 0
	case "import":
		return n == 1 && validImport(a[0])
	case "start", "stop":
		if n > 0 && date(a[0]) {
			a = a[1:]
		}
		return labels(a)
	case "continue":
		return n == 0 || n == 1 && date(a[0])
	case "track":
		return n >= 2 && ordered(a[0], a[1]) && labels(a[2:])
	case "export", "summary", "day", "week", "month", "gaps":
		return n == 0 || n == 2 && ordered(a[0], a[1])
	}
	if n == 0 || !id.MatchString(a[0]) {
		return false
	}
	switch job {
	case "split", "fill", "delete":
		return n == 1
	case "join":
		return n == 2 && id.MatchString(a[1]) && a[0] != a[1]
	case "tag", "retag", "untag":
		return n >= 2 && labels(a[1:])
	case "annotate":
		return n == 2 && labels(a[1:])
	case "move", "modify-start", "modify-end":
		return n == 2 && date(a[1])
	case "modify-range":
		return n == 3 && ordered(a[1], a[2])
	case "resize", "lengthen", "shorten":
		return n == 2 && duration.MatchString(a[1]) && strings.ContainsAny(a[1], "123456789")
	}
	return false
}

func labels(a []string) bool {
	for _, s := range a {
		if numeric.MatchString(s) || datePrefix.MatchString(s) || duration.MatchString(s) || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "-") {
			return false
		}
	}
	return true
}

func (r Request) args() []string {
	args := strings.Split(r.Job, "-")
	a := r.Values
	switch r.Job {
	case "get":
		return append(args, "dom.active")
	case "import":
		return append(args, platform.FileArg(a[0]))
	case "modify-range":
		return append(args, a[0], a[1], "-", a[2])
	case "track", "export", "summary", "day", "week", "month", "gaps":
		if len(a) >= 2 {
			return append(append(args, a[0], "-"), a[1:]...)
		}
	}
	return append(args, a...)
}

func invalid(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.UsageInvalid, "timewarrior.invalid", "timewarrior.hint", nil)
	return &o
}

func failed(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.Runtime, "timewarrior.runtime", "timewarrior.hint", nil)
	return &o
}

func (r Request) program() wrap.Program {
	return wrap.Program{Name: "timew", Manifest: r.Manifest, Env: map[string]string{"TIMEWARRIORDB": r.Folder, "LC_ALL": "C"}, OutputLimit: 8 << 20}
}

func (r Request) Check(ctx context.Context, c provider.Call) *contract.Outcome {
	if r.Folder == "" || !valid(r.Job, r.Values) {
		return invalid(c)
	}
	info, err := os.Stat(r.Folder)
	if err != nil || !info.IsDir() {
		return invalid(c)
	}
	if !r.Write {
		if info, err := os.Stat(r.Folder + "/data"); err != nil || !info.IsDir() {
			return invalid(c)
		}
	}
	if !validDatabase(r.Folder) {
		return failed(c)
	}
	if _, problem := wrap.Check(ctx, c, r.program()); problem != nil {
		return problem
	}
	if r.Write && len(r.Values) > 0 && id.MatchString(r.Values[0]) {
		if _, err := os.Stat(r.Folder + "/data"); err != nil {
			return invalid(c)
		}
		before, problem := r.snapshot(ctx, c, "export")
		if problem != nil {
			return problem
		}
		for _, s := range r.Values {
			if id.MatchString(s) && !contains(before.Intervals, s) {
				return invalid(c)
			}
		}
	}
	return nil
}

func (r Request) run(ctx context.Context, c provider.Call, args ...string) (string, *contract.Outcome) {
	p := r.program()
	p.Args = append([]string{":yes", ":nocolor"}, args...)
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return "", problem
	}
	if end.Exit != 0 {
		// sources/help.txt records the refusal from delete @99.
		if strings.Contains(string(end.Stderr), "does not correspond to any tracking") {
			return "", invalid(c)
		}
		return "", failed(c)
	}
	return strings.TrimSpace(ansi.ReplaceAllString(string(end.Stdout), "")), nil
}

func (r Request) snapshot(ctx context.Context, c provider.Call, args ...string) (Result, *contract.Outcome) {
	var out Result
	raw, problem := r.run(ctx, c, args...)
	if problem != nil {
		return out, problem
	}
	if json.Unmarshal([]byte(raw), &out.Intervals) != nil || out.Intervals == nil {
		return out, failed(c)
	}
	for _, row := range out.Intervals {
		if row.ID < 1 || !validSpan(row.Start, row.End) {
			return out, failed(c)
		}
		if row.End == "" {
			out.Active = true
		}
	}
	out.Text = raw
	return out, nil
}

func (r Request) Run(ctx context.Context, c provider.Call) (Result, *contract.Outcome) {
	if r.Job == "export" {
		return r.snapshot(ctx, c, r.args()...)
	}
	text, problem := r.run(ctx, c, r.args()...)
	if problem != nil {
		return Result{}, problem
	}
	out, problem := r.snapshot(ctx, c, "export")
	if problem != nil {
		return Result{}, problem
	}
	if r.Job == "get" && ((out.Active && text != "1") || (!out.Active && text != "0")) {
		return Result{}, failed(c)
	}
	out.Text = text
	return out, nil
}

func contains(rows []Interval, s string) bool {
	for _, row := range rows {
		if "@"+strconv.Itoa(row.ID) == s {
			return true
		}
	}
	return false
}
