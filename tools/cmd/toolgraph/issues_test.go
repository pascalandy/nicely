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
	bodies  map[int]string
	changes []string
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
	case "edit":
		number, _ := strconv.Atoi(args[2])
		f.bodies[number] = stdin
		f.changes = append(f.changes, "edit "+args[2])
		return "", nil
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
	gh := &fakeGitHub{bodies: map[int]string{1: videoBody, epicIssue: "## Outcome\n\nAn old Epic\n"}}
	out := sync(t, root, gh, false)
	for _, want := range []string{
		"missing  audio: no issue yet. Create it under Epic #520, then add its number as the key issue\n",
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

// TestIssuesWriteIsSafeTwice proves --write: it updates the issue that differs, creates none, and changes nothing on a second run.
func TestIssuesWriteIsSafeTwice(t *testing.T) {
	root := repositoryRoot(t)
	gh := &fakeGitHub{bodies: map[int]string{1: videoBody, epicIssue: "An old Epic"}}
	out := sync(t, root, gh, true)
	if !slices.Equal(gh.changes, []string{"edit 520"}) {
		t.Errorf("the first run made these changes: %v\n%s", gh.changes, out)
	}
	for _, line := range []string{"missing  audio: no issue yet", "same     #1 video\n", "updated  #520 the Epic", "1 of 2 issues updated from the tool graph, and 1 collections have no issue\n"} {
		if !strings.Contains(out, line) {
			t.Errorf("the first run lacks %q:\n%s", line, out)
		}
	}
	if !strings.Contains(gh.bodies[epicIssue], "| `audio` | Audio | an audio file | 4 | pending |") {
		t.Errorf("the Epic does not show the collection without an issue:\n%s", gh.bodies[epicIssue])
	}
	gh.changes = nil
	out = sync(t, root, gh, true)
	if len(gh.changes) > 0 || !strings.Contains(out, "0 of 2 issues updated from the tool graph, and 1 collections have no issue\n") {
		t.Errorf("the second run changed GitHub: %v\n%s", gh.changes, out)
	}
	if data, _ := os.ReadFile(filepath.Join(root, graphFile)); string(data) != valid {
		t.Errorf("--write changed the graph:\n%s", data)
	}
}

// TestIssuesRefusesABrokenGraph proves that no issue follows a graph that the check refuses.
func TestIssuesRefusesABrokenGraph(t *testing.T) {
	root := repositoryRoot(t)
	if err := os.WriteFile(filepath.Join(root, graphFile), []byte(strings.ReplaceAll(valid, `"api"`, `"web"`)), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{bodies: map[int]string{}}
	err := issueSync{root: root, write: true, gh: gh.run, out: &strings.Builder{}}.run()
	if err == nil || !strings.Contains(err.Error(), "the tool graph has 1 problems, so no issue is compared") || len(gh.changes) > 0 {
		t.Errorf("a broken graph reached GitHub: %v %v", err, gh.changes)
	}
	if err := run([]string{"issues", root, "--force"}, &strings.Builder{}); err == nil || !strings.HasPrefix(err.Error(), "usage: ") {
		t.Errorf("an unknown flag returned %v", err)
	}
}
