package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

// claims compares counts above lists and wait sentences targeting done
// milestones against repository state.
type claims struct {
	done map[string]string
}

var (
	waitClauseCut = regexp.MustCompile(`(?i)(?:;\s*|,\s+(?:but|while|whereas|so|yet)\s+)`)
	waitLeadSub   = regexp.MustCompile(`(?i)^\s*(?:after|before|once|since|when|while|whenever|although|though|if|unless|until|because)\b[^,]*,\s*`)
	waitObj       = regexp.MustCompile(`(?i)\b(?:(?:wait|waits|waiting)\s+(?:for|on|in|until)|(?:await|awaits|awaiting)|upcoming\s+(?:in|for))\b`)
	waitObjStop   = regexp.MustCompile(`(?i)\b(?:after|before|once|since|when|while|whenever|although|though|if|unless|because|that|which|who)\b`)
	waitSubj      = regexp.MustCompile(`(?i)\b(?:is|are|has|have|stays|remains)\s+(?:upcoming|not yet)\b`)
	waitSubjCut   = regexp.MustCompile(`(?i)(?:,|;|\b(?:that|which|who|while|whereas|but|although|though|after|before|once|since|when)\b)`)
	mdLinkFull    = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)\)`)
	mdTarget      = regexp.MustCompile(`\]\([^)\s]*\)`)
	status        = regexp.MustCompile(`^Status:\s*(\S+)`)
)

// newClaims reads the state of each milestone under root.
func newClaims(root string) claims {
	c := claims{done: map[string]string{}}
	entries, _ := os.ReadDir(filepath.Join(root, milestoneDir))
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, milestoneDir, e.Name()))
		if err != nil || e.IsDir() {
			continue
		}
		for l := range markdown.Lines(pageDocument(string(data))) {
			line := l.Text
			if m := status.FindStringSubmatch(line); m != nil && m[1] == "done" {
				c.done[path.Join(milestoneDir, e.Name())] = "done"
				break
			}
		}
	}
	return c
}

// check returns list-count and stale-wait contradictions in file.
func (c claims) check(file, text string) []string {
	var problems []string
	var fenceIndented bool
	var header []string
	var cnt counter
	note := func(p string) {
		if p != "" {
			problems = append(problems, p)
		}
	}
	for l := range markdown.Lines(pageDocument(text), markdown.Code) {
		line, i := l.Content(), l.Number-1
		if l.Fence == markdown.Open {
			fenceIndented = strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		}
		if !l.Visible() {
			kind := otherLine
			if l.Kind == markdown.Code && fenceIndented {
				kind = indentedLine
			}
			note(cnt.read(file, 0, kind, 0))
			continue
		}
		cells, _ := tableRow(line, &header)
		quiet := cells != nil
		prose := markdown.WithoutCode(line)
		kind, want := kindOf(line, prose, quiet)
		note(cnt.read(file, i+1, kind, want))
		if quiet {
			continue
		}
		for _, p := range c.staleWaits(file, prose) {
			problems = append(problems, fmt.Sprintf("%s:%d: %s", file, i+1, p))
		}
	}
	note(cnt.read(file, 0, endOfText, 0))
	return problems
}

type (
	doneRef    struct{ key, label string }
	clauseSpan struct{ raw, masked string }
)

// staleWaits reports each done milestone that a wait phrase targets.
func (c claims) staleWaits(file, prose string) []string {
	var problems []string
	for _, sentence := range sentences(prose) {
		masked := maskTargets(sentence)
		seen := map[string]bool{}
		var named []string
		add := func(span string) {
			for _, ref := range c.doneRefs(file, span) {
				if !seen[ref.key] {
					seen[ref.key] = true
					named = append(named, ref.label)
				}
			}
		}
		for _, cl := range splitClauses(sentence, masked) {
			raw, mcl := trimLeadSub(cl.raw, cl.masked)
			for _, m := range waitObj.FindAllStringIndex(mcl, -1) {
				tail := mcl[m[1]:]
				end := len(tail)
				if stop := waitObjStop.FindStringIndex(tail); stop != nil {
					end = stop[0]
				}
				add(raw[m[1] : m[1]+end])
			}
			for _, m := range waitSubj.FindAllStringIndex(mcl, -1) {
				head := mcl[:m[0]]
				start := 0
				if cuts := waitSubjCut.FindAllStringIndex(head, -1); len(cuts) > 0 {
					start = cuts[len(cuts)-1][1]
				}
				add(raw[start:m[0]])
			}
		}
		for _, n := range named {
			problems = append(problems, n+", but the sentence still waits for it. Say what it brought, or name what still waits")
		}
	}
	return problems
}

// doneRefs returns each done milestone link found in span.
func (c claims) doneRefs(file, span string) []doneRef {
	var out []doneRef
	for _, l := range mdLinkFull.FindAllStringSubmatch(span, -1) {
		name, _, _ := strings.Cut(l[1], "#")
		target := file
		if name != "" {
			target = path.Clean(path.Join(path.Dir(file), name))
		}
		if state, ok := c.done[target]; ok {
			out = append(out, doneRef{target, fmt.Sprintf("%s is %s", l[1], state)})
		}
	}
	return out
}

// maskTargets replaces Markdown link targets with spaces of equal byte length.
func maskTargets(s string) string {
	b := []byte(s)
	for _, m := range mdTarget.FindAllStringIndex(s, -1) {
		for i := m[0]; i < m[1]; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

func splitClauses(raw, masked string) []clauseSpan {
	var out []clauseSpan
	start := 0
	for _, m := range waitClauseCut.FindAllStringIndex(masked, -1) {
		out = append(out, clauseSpan{raw[start:m[0]], masked[start:m[0]]})
		start = m[1]
	}
	return append(out, clauseSpan{raw[start:], masked[start:]})
}

func trimLeadSub(raw, masked string) (string, string) {
	for loc := waitLeadSub.FindStringIndex(masked); loc != nil; loc = waitLeadSub.FindStringIndex(masked) {
		raw, masked = raw[loc[1]:], masked[loc[1]:]
	}
	return raw, masked
}

// sentences splits a line at each end of a sentence.
func sentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i+1 < len(line); i++ {
		if strings.ContainsRune(".!?", rune(line[i])) && line[i+1] == ' ' {
			out = append(out, line[start:i+1])
			start = i + 2
		}
	}
	return append(out, line[start:])
}
