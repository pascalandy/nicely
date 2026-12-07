package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakeGitHub holds the issues of a repository, and records each gh call that would change it.
type fakeGitHub struct {
	bodies, titles map[int]string
	changes        []string
}

func (f *fakeGitHub) run(stdin string, args ...string) (string, error) {
	flag := func(name string) string { return args[slices.Index(args, name)+1] }
	if len(args) < 4 || args[0] != "issue" || flag("--repo") != githubRepo {
		return "", fmt.Errorf("unexpected gh call: %v", args)
	}
	switch args[1] {
	case "view":
		number, _ := strconv.Atoi(args[2])
		body, ok := f.bodies[number]
		if !ok {
			return "", fmt.Errorf("no issue %d", number)
		}
		return body + "\n", nil
	case "list":
		for number, title := range f.titles {
			if flag("--search") == `in:title "`+title+`"` {
				return fmt.Sprintf(`[{"number":%d,"title":%q},{"number":99,"title":%q}]`, number, title, title+" again"), nil
			}
		}
		return "[]", nil
	case "edit":
		number, _ := strconv.Atoi(args[2])
		f.bodies[number] = stdin
		f.changes = append(f.changes, "edit "+args[2])
		return "", nil
	case "create":
		number := 600 + len(f.bodies)
		f.bodies[number], f.titles[number] = stdin, flag("--title")
		f.changes = append(f.changes, "create "+strings.Join(args[2:], " "))
		return fmt.Sprintf("https://github.com/%s/issues/%d\n", githubRepo, number), nil
	}
	return "", errors.New("unexpected gh call: " + args[1])
}

// repositoryRoot writes the graph of two collections, where audio has no issue, and returns its root.
func repositoryRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(filepath.Dir(graphFile)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"README.md": readme, "graph.toml": valid} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func sync(t *testing.T, root string, gh *fakeGitHub, write bool) string {
	t.Helper()
	var out strings.Builder
	if err := (issueSync{root: root, write: write, diff: true, gh: gh.run, out: &out}).run(); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	return out.String()
}

// TestIssuesReportsAndChangesNothing proves the default mode: it names what differs, and makes no call that writes.
func TestIssuesReportsAndChangesNothing(t *testing.T) {
	root := repositoryRoot(t)
	gh := &fakeGitHub{bodies: map[int]string{1: videoBody, epicIssue: "## Outcome\n\nAn old Epic\n"}, titles: map[int]string{}}
	out := sync(t, root, gh, false)
	for _, want := range []string{
		"missing  audio: no issue yet\n",
		"same     #1 video\n",
		"differs  #520 the Epic: 1 lines removed, 54 added\n",
		"  - An old Epic\n",
		"  + | `audio` | Audio | an audio file | 4 | pending |\n",
		"1 of 2 issues differ from the tool graph, and 1 collections have no issue. Nothing changed on GitHub: just tool-issues --write updates them\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	if len(gh.changes) > 0 {
		t.Errorf("the default mode changed GitHub: %v", gh.changes)
	}
	if data, _ := os.ReadFile(filepath.Join(root, graphFile)); string(data) != valid {
		t.Errorf("the default mode changed the graph:\n%s", data)
	}
}

// TestIssuesWriteIsSafeTwice proves --write: one issue created with its labels and parent, one updated, and nothing on a second run.
func TestIssuesWriteIsSafeTwice(t *testing.T) {
	root := repositoryRoot(t)
	gh := &fakeGitHub{bodies: map[int]string{1: videoBody, epicIssue: "An old Epic"}, titles: map[int]string{}}
	out := sync(t, root, gh, true)
	want := []string{
		"create --repo pascalandy/nicely --title Collection `audio`: candidate tools to distill --body-file - --parent 520 --label 2-type:task --label 1-needs-triage --label 3-pty:p2",
		"edit 520",
	}
	if !slices.Equal(gh.changes, want) {
		t.Errorf("the first run made these changes:\n%s\n%s", strings.Join(gh.changes, "\n"), out)
	}
	for _, line := range []string{"created  #602 audio: commit docs/tool-graph/graph.toml, which now names the issue\n", "same     #602 audio\n", "updated  #520 the Epic", "1 of 3 issues updated from the tool graph\n"} {
		if !strings.Contains(out, line) {
			t.Errorf("the first run lacks %q:\n%s", line, out)
		}
	}
	data, _ := os.ReadFile(filepath.Join(root, graphFile))
	if string(data) != strings.Replace(valid, "asks = \"convert, join\"\nnotes = []\n", "asks = \"convert, join\"\nissue = 602\nnotes = []\n", 1) {
		t.Errorf("the graph does not name the issue of audio, or changed elsewhere:\n%s", data)
	}
	if !strings.Contains(gh.bodies[epicIssue], "| `audio` | Audio | an audio file | 4 | #602 |") {
		t.Errorf("the Epic does not link the new issue:\n%s", gh.bodies[epicIssue])
	}
	gh.changes = nil
	out = sync(t, root, gh, true)
	if len(gh.changes) > 0 || !strings.Contains(out, "0 of 3 issues updated from the tool graph\n") {
		t.Errorf("the second run changed GitHub: %v\n%s", gh.changes, out)
	}
	if out = sync(t, root, gh, false); !strings.Contains(out, "3 issues match the tool graph\n") {
		t.Errorf("the default mode after --write:\n%s", out)
	}
}

// TestIssuesReusesAnIssueByItsTitle proves the recovery of a run that created an issue and stopped before it recorded the number.
func TestIssuesReusesAnIssueByItsTitle(t *testing.T) {
	root := repositoryRoot(t)
	gh := &fakeGitHub{
		bodies: map[int]string{1: videoBody, 7: "a body from the stopped run", epicIssue: "An old Epic"},
		titles: map[int]string{7: "Collection `audio`: candidate tools to distill"},
	}
	out := sync(t, root, gh, true)
	if !slices.Equal(gh.changes, []string{"edit 7", "edit 520"}) || !strings.Contains(out, "reused   #7 audio") {
		t.Errorf("the run did not reuse the issue 7: %v\n%s", gh.changes, out)
	}
}

// TestIssuesRefusesABrokenGraph proves that no issue follows a graph that the check refuses.
func TestIssuesRefusesABrokenGraph(t *testing.T) {
	root := repositoryRoot(t)
	if err := os.WriteFile(filepath.Join(root, graphFile), []byte(strings.ReplaceAll(valid, `"api"`, `"web"`)), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{bodies: map[int]string{}, titles: map[int]string{}}
	err := issueSync{root: root, write: true, gh: gh.run, out: &strings.Builder{}}.run()
	if err == nil || !strings.Contains(err.Error(), "the tool graph has 1 problems, so no issue is compared") || len(gh.changes) > 0 {
		t.Errorf("a broken graph reached GitHub: %v %v", err, gh.changes)
	}
	if err := run([]string{"issues", root, "--force"}, &strings.Builder{}); err == nil || !strings.HasPrefix(err.Error(), "usage: ") {
		t.Errorf("an unknown flag returned %v", err)
	}
}
