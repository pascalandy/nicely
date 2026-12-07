package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	githubRepo = "pascalandy/nicely"
	// epicIssue is the Epic that lists the collections, and the parent of each collection issue.
	epicIssue = 520
)

// issueLabels are the labels of a collection issue that the command creates.
var issueLabels = []string{"2-type:task", "1-needs-triage", "3-pty:p2"}

// github runs gh with args and stdin, and returns its standard output. A test replaces it.
type github func(stdin string, args ...string) (string, error)

func runGH(stdin string, args ...string) (string, error) {
	cmd := exec.Command("gh", args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gh %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// issueSync compares each collection issue and the Epic with the bodies that the graph of root renders.
// Without write, it changes nothing: it reports each issue that differs, and each collection without an issue.
// With write, it creates each missing issue, records its number in the graph file, and updates each issue that differs.
// A second run with write finds every issue the same, so it changes nothing.
type issueSync struct {
	root        string
	write, diff bool
	gh          github
	out         io.Writer
}

// say prints one line of the report. A report that cannot be written stops no change that GitHub already took.
func (s issueSync) say(format string, args ...any) {
	_, _ = fmt.Fprintf(s.out, format, args...)
}

func (s issueSync) run() error {
	fsys := os.DirFS(s.root)
	g, problems, err := loadGraph(fsys)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("the tool graph has %d problems, so no issue is compared. Run just tool-graph", len(problems))
	}
	legend, err := readLegend(fsys)
	if err != nil {
		return err
	}
	missing := 0
	for i, c := range g.collections {
		if c.Issue != 0 {
			continue
		}
		if !s.write {
			missing++
			s.say("missing  %s: no issue yet\n", c.id)
			continue
		}
		if g.collections[i].Issue, err = s.create(g, c, legend); err != nil {
			return err
		}
	}
	differ := 0
	compare := func(issue int, name, body string) error {
		if issue == 0 {
			return nil
		}
		current, err := s.gh("", "issue", "view", strconv.Itoa(issue), "--repo", githubRepo, "--json", "body", "--jq", ".body")
		if err != nil {
			return err
		}
		if normal(current) == normal(body) {
			s.say("same     #%d %s\n", issue, name)
			return nil
		}
		differ++
		removed, added := changedLines(normal(current), normal(body))
		verdict := "differs"
		if s.write {
			if _, err := s.gh(body, "issue", "edit", strconv.Itoa(issue), "--repo", githubRepo, "--body-file", "-"); err != nil {
				return err
			}
			verdict = "updated"
		}
		s.say("%-8s #%d %s: %d lines removed, %d added\n", verdict, issue, name, len(removed), len(added))
		if s.diff {
			for _, line := range removed {
				s.say("  - %s\n", line)
			}
			for _, line := range added {
				s.say("  + %s\n", line)
			}
		}
		return nil
	}
	for _, c := range g.collections {
		body, err := g.collectionBody(c, legend)
		if err != nil {
			return err
		}
		if err := compare(c.Issue, c.id, body); err != nil {
			return err
		}
	}
	epic, err := g.epicBody(legend)
	if err != nil {
		return err
	}
	if err := compare(epicIssue, "the Epic", epic); err != nil {
		return err
	}
	total := len(g.collections) + 1 - missing
	switch {
	case s.write:
		s.say("%d of %d issues updated from the tool graph\n", differ, total)
	case differ+missing == 0:
		s.say("%d issues match the tool graph\n", total)
	default:
		s.say("%d of %d issues differ from the tool graph, and %d collections have no issue. Nothing changed on GitHub: just tool-issues --write updates them\n", differ, total, missing)
	}
	return nil
}

// create returns the issue of a collection that has none in the graph, and records it in the graph file.
// It reuses an issue with the same title, which a run that stopped before the record leaves behind.
func (s issueSync) create(g graph, c collection, legend string) (int, error) {
	title := collectionTitle(c)
	found, err := s.gh("", "issue", "list", "--repo", githubRepo, "--state", "all", "--limit", "20", "--search", `in:title "`+title+`"`, "--json", "number,title")
	if err != nil {
		return 0, err
	}
	type match struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	}
	var matches []match
	if err := json.Unmarshal([]byte(found), &matches); err != nil {
		return 0, fmt.Errorf("gh issue list: %w", err)
	}
	number, verdict := 0, "reused"
	if at := slices.IndexFunc(matches, func(m match) bool { return m.Title == title }); at >= 0 {
		number = matches[at].Number
	} else {
		body, err := g.collectionBody(c, legend)
		if err != nil {
			return 0, err
		}
		args := []string{"issue", "create", "--repo", githubRepo, "--title", title, "--body-file", "-", "--parent", strconv.Itoa(epicIssue)}
		for _, label := range issueLabels {
			args = append(args, "--label", label)
		}
		url, err := s.gh(body, args...)
		if err != nil {
			return 0, err
		}
		if number, err = strconv.Atoi(path.Base(strings.TrimSpace(url))); err != nil {
			return 0, fmt.Errorf("gh issue create printed %q, which ends with no issue number", strings.TrimSpace(url))
		}
		verdict = "created"
	}
	if err := recordIssue(s.root, c.id, number); err != nil {
		return 0, err
	}
	s.say("%-8s #%d %s: commit %s, which now names the issue\n", verdict, number, c.id, graphFile)
	return number, nil
}

// recordIssue writes the issue key of a collection before its notes key, then proves that the graph reads back with it.
func recordIssue(root, id string, number int) error {
	file := filepath.Join(root, filepath.FromSlash(graphFile))
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	table := slices.IndexFunc(lines, func(line string) bool {
		return line == "[collection."+id+"]" || line == "[collection."+strconv.Quote(id)+"]"
	})
	by := fmt.Errorf("%s: add the line issue = %d to the table [collection.%s] by hand", graphFile, number, id)
	if table < 0 {
		return by
	}
	notes := slices.IndexFunc(lines[table+1:], func(line string) bool { return strings.HasPrefix(line, "notes") || strings.HasPrefix(line, "[") })
	if notes < 0 || !strings.HasPrefix(lines[table+1+notes], "notes") {
		return by
	}
	edited := strings.Join(slices.Insert(lines, table+1+notes, fmt.Sprintf("issue = %d", number)), "\n")
	g, problems := parseGraph(edited)
	if len(problems) > 0 || !slices.ContainsFunc(g.collections, func(c collection) bool { return c.id == id && c.Issue == number }) {
		return by
	}
	return os.WriteFile(file, []byte(edited), 0o644)
}

// normal removes what GitHub can change in a body without a change of text: line ends and the trailing blank lines.
func normal(body string) string {
	return strings.TrimRight(strings.ReplaceAll(body, "\r\n", "\n"), " \t\n")
}

// changedLines returns the lines that only the old text holds, and those that only the new text holds, in their order.
// A line that both hold as many times is unchanged, even when it moved.
func changedLines(old, new string) (removed, added []string) {
	count := map[string]int{}
	for line := range strings.SplitSeq(new, "\n") {
		count[line]++
	}
	for line := range strings.SplitSeq(old, "\n") {
		if count[line]--; count[line] < 0 {
			removed = append(removed, line)
		}
	}
	for line := range strings.SplitSeq(new, "\n") {
		if count[line] > 0 {
			count[line]--
			added = append(added, line)
		}
	}
	return removed, added
}
