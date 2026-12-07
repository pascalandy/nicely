package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	githubRepo = "pascalandy/nicely"
	// epicIssue is the Epic that lists the collections.
	epicIssue = 520
)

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
// With write, it updates each issue that differs, so a second run changes nothing.
// It creates no issue and never writes the graph file: a person creates the issue of a new collection.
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
	for _, c := range g.collections {
		if c.Issue == 0 {
			missing++
			s.say("missing  %s: no issue yet. Create it under Epic #%d, then add its number as the key issue\n", c.id, epicIssue)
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
		s.say("%d of %d issues updated from the tool graph, and %d collections have no issue\n", differ, total, missing)
	case differ+missing == 0:
		s.say("%d issues match the tool graph\n", total)
	default:
		s.say("%d of %d issues differ from the tool graph, and %d collections have no issue. Nothing changed on GitHub: just tool-issues --write updates them\n", differ, total, missing)
	}
	return nil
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
