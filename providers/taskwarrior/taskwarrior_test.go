package taskwarrior

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

type flags = map[string]string

// example is one valid call. Writes names a call that changes a file.
type example struct {
	path   string
	args   []string
	opts   flags
	lists  map[string][]string
	writes bool
	want   string
}

var yes = flags{"force": "true"}

var examples = []example{
	{path: "report", args: []string{"list", "+shop"}, opts: flags{"limit": "1"}, want: "total | 2"},
	{path: "export", want: "milk"},
	{path: "count", args: []string{"project:Home"}, want: "count | 2"},
	{path: "ids", want: "4"},
	{path: "uuids", want: "11111111-0000"},
	{path: "values", args: []string{"project", "+shop"}, want: "Work"},
	{path: "get", args: []string{"1.due.year"}, want: "2030"},
	{path: "projects", want: "Home.sub"},
	{path: "tags", want: "shop"},
	{path: "summary", want: "33"},
	{path: "stats", want: "sync_backlog | 5"},
	{path: "history", opts: flags{"by": "day"}, want: "added | 3"},
	{path: "history", opts: flags{"by": "week"}, want: "added | 3"},
	{path: "history", want: "completed | 1"},
	{path: "history-chart", want: "periods | 2"},
	{path: "burndown", opts: flags{"by": "year"}, want: "scale | 8"},
	{path: "timesheet", want: "started | 1"},
	{path: "calendar", args: []string{"12", "2026"}, want: "months | 2"},
	{path: "calculate", args: []string{"6 * 7"}, want: "42"},
	{path: "check", want: "valid | true"},
	{path: "reports", want: "Most details"},
	{path: "columns", args: []string{"due"}, want: "date"},
	{path: "udas", want: "H,M,L"},
	{path: "colors", want: "color.due"},
	{path: "colors", opts: flags{"sample": "red"}, want: "codes | 31"},
	{path: "colors", opts: flags{"palette": "true"}, want: "Gray ramp"},
	{path: "config list", want: "weekstart | sunday"},
	{path: "context list", want: "work"},
	{path: "context show", want: "name | work"},
	{path: "add", args: []string{"bread"}, opts: flags{"project": "Home", "due": "friday"}, lists: map[string][]string{"tag": {"shop"}, "set": {"status=waiting"}}, writes: true, want: "urgency | 1.5"},
	{path: "log", args: []string{"bread"}, writes: true, want: "completed"},
	{path: "duplicate", args: []string{"milk"}, opts: yes, writes: true, want: "added | 2"},
	{path: "modify", args: []string{"milk"}, opts: flags{"description": "x", "force": "true"}, lists: map[string][]string{"untag": {"shop"}}, writes: true, want: "new milk"},
	{path: "append", args: []string{"milk"}, opts: flags{"text": "x"}, writes: true, want: "new milk"},
	{path: "prepend", args: []string{"milk"}, opts: flags{"text": "x"}, writes: true, want: "new milk"},
	{path: "annotate", args: []string{"milk"}, opts: flags{"text": "x"}, writes: true, want: "new milk"},
	{path: "denotate", args: []string{"milk"}, opts: flags{"text": "x", "force": "true"}, writes: true, want: "changed | 2"},
	{path: "start", args: []string{"milk"}, writes: true, want: "changed | 2"},
	{path: "stop", args: []string{"milk"}, opts: flags{"recurrences": "true"}, writes: true, want: "changed | 2"},
	{path: "undo", opts: yes, writes: true, want: "removed | 1"},
	{path: "refresh", writes: true, want: "added | 1"},
	{path: "import", args: []string{"$D/t.json"}, writes: true, want: "added | 2"},
	{path: "import-v2", writes: true, want: "added | 1"},
	{path: "sync", opts: flags{"folder": "$D/shared"}, writes: true, want: "sent | 5"},
	{path: "config set", args: []string{"uda.x.type", "string"}, writes: true, want: "value | string"},
	{path: "config unset", args: []string{"extra"}, opts: yes, writes: true, want: "previous | 1"},
	{path: "context define", args: []string{"home", "project:Home"}, writes: true, want: "read | project:Home"},
	{path: "context use", args: []string{"other"}, writes: true, want: "active | true"},
	{path: "context none", writes: true, want: "active | false"},
	{path: "context delete", args: []string{"other"}, opts: yes, writes: true, want: "name | other"},
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestExamples checks the text for a human, and that only a write without a dry run changes a file.
func TestExamples(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	tool(t, "")
	seen := map[string]bool{}
	t.Run("all", func(t *testing.T) {
		for _, e := range examples {
			seen["taskwarrior "+e.path] = true
			t.Run(e.path, func(t *testing.T) {
				t.Parallel()
				e.proves(t)
			})
		}
	})
	for path := range Provider.Handlers {
		// The next test covers the verbs that need another state, or one task.
		if !seen[path] && !strings.Contains("taskwarrior info, taskwarrior done, taskwarrior delete, taskwarrior purge", path) {
			t.Errorf("%s has no example", path)
		}
	}
	if left := state(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a private folder stays: %s", left)
	}
}

func (e example) proves(t *testing.T) {
	t.Helper()
	dir := folder(t)
	before, call := state(t, dir), e.call(t, dir)
	if e.writes {
		call.Flags["dry-run"] = "true"
		v, data := run(t, call)
		if v.Exit != 0 || data["dry_run"] != true || data["pending_checks"] == nil {
			t.Errorf("dry run: %+v %v", v, data)
		}
		delete(call.Flags, "dry-run")
	} else if v, _ := run(t, call); v.Exit != 0 {
		t.Errorf("%+v", v)
	}
	if state(t, dir) != before {
		t.Error("a call that must not write changed a file")
	}
	var stdout bytes.Buffer
	call.JSON, call.Stdout = false, &stdout
	if v, _ := run(t, call); v.Exit != 0 || !strings.Contains(stdout.String(), e.want) {
		t.Errorf("%+v %q", v, stdout.String())
	}
	if e.writes && state(t, dir) == before {
		t.Error("the write changed nothing")
	}
}

// TestStates covers the verbs that depend on the state of the task.
func TestStates(t *testing.T) {
	tool(t, "")
	for path, tc := range map[string]struct{ line, want string }{"done": {one, "completed"}, "delete": {one, "deleted"}, "purge": {two, ""}, "info": {one, "pending"}} {
		dir := folder(t)
		put(t, dir, "data/taskchampion.sqlite3", tc.line)
		v, data := run(t, example{path: path, args: []string{"x"}, opts: yes}.call(t, dir))
		raw, err := json.Marshal(data)
		if v.Exit != 0 || err != nil || !strings.Contains(string(raw), tc.want) || path == "purge" && data["removed"] != 1.0 || path == "info" && data["count"] != 1.0 {
			t.Errorf("%s: %+v %s", path, v, raw)
		}
	}
}

// TestSecrets checks that no answer holds a secret of the config.
func TestSecrets(t *testing.T) {
	tool(t, "")
	dir := folder(t)
	put(t, dir, "rc", "sync.encryption_secret=hunter\nsync.aws.access_key_id=hunter\n")
	v, data := run(t, example{path: "config list"}.call(t, dir))
	raw, err := json.Marshal(data)
	if v.Exit != 0 || err != nil || strings.Contains(string(raw), "hunter") || strings.Count(string(raw), "[hidden]") != 2 {
		t.Errorf("%+v %s", v, raw)
	}
}
