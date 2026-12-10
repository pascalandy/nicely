package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// A claim is a fact that a sentence states about another part of the
// repository, which a machine can read there. claims.check compares two
// kinds of claim with their source, so that the prose cannot contradict it:
//
//   - A count that introduces a list, such as "has twelve recipes:", equals
//     the items of that list. At the parent of 301ac4b4, the provider
//     repository contract said eleven above twelve recipes.
//   - A sentence that waits for a milestone, an item, or a card names none
//     that is done. At the parent of 301ac4b4, XT-103 still waited for M18,
//     which had shipped.
//
// Whether any other sentence is true needs a reader: the review of
// Merge after an independent review in dev-preferences.md.
type claims struct {
	// done maps the path of a done milestone or a Shipped item, and the ID
	// of a done card, to the word of its state.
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

// newClaims reads the state of each milestone, item, and card of root.
func newClaims(root string, items []*item) claims {
	c := claims{done: map[string]string{}}
	for _, m := range items {
		if m.status == "Shipped" {
			c.done[m.path] = "Shipped"
		}
		for _, k := range m.cards {
			if k.status == "done" {
				c.done[k.id] = "done"
			}
		}
	}
	entries, _ := os.ReadDir(filepath.Join(root, milestoneDir))
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, milestoneDir, e.Name()))
		if err != nil || e.IsDir() {
			continue
		}
		for line := range strings.Lines(string(data)) {
			if m := status.FindStringSubmatch(line); m != nil && m[1] == "done" {
				c.done[path.Join(milestoneDir, e.Name())] = "done"
				break
			}
		}
	}
	return c
}

// check returns the claims of text, the content of file, that the
// repository contradicts. A counter reads the count claims, and staleWaits
// reads each line of prose.
func (c claims) check(file, text string) []string {
	var problems []string
	var f fence
	var fenceIndented bool
	var header []string
	var cnt counter
	note := func(p string) {
		if p != "" {
			problems = append(problems, p)
		}
	}
	for i, line := range strings.Split(text, "\n") {
		wasOpen := f.open != ""
		inFence := f.in(line)
		if inFence && !wasOpen {
			fenceIndented = strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		}
		if inFence {
			kind := otherLine
			if fenceIndented {
				kind = indentedLine
			}
			note(cnt.read(file, 0, kind, 0))
			continue
		}
		cells, _ := tableRow(line, &header)
		quiet := cells != nil
		prose := codeSpan.ReplaceAllString(line, "")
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

// staleWaits reads prose, a line of file outside code. It reports each
// reference that a wait phrase targets, or marks pending, once per sentence.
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

// doneRefs returns each done milestone, Shipped item, or done card in span.
// A Markdown link resolves once through its target, avoiding duplicate reports.
func (c claims) doneRefs(file, span string) []doneRef {
	var out []doneRef
	bare := mdLinkFull.ReplaceAllStringFunc(span, func(match string) string {
		l := mdLinkFull.FindStringSubmatch(match)
		name, anchor, _ := strings.Cut(l[1], "#")
		target := file
		if name != "" {
			target = path.Clean(path.Join(path.Dir(file), name))
		}
		// A section of a Shipped item, such as its Later, can still wait.
		// A section that is a card is as done as that card.
		if strings.HasPrefix(target, backlogDir+"/") && anchor != "" {
			if id := cardOfAnchor(anchor); id != "" {
				if state, ok := c.done[id]; ok {
					out = append(out, doneRef{id, fmt.Sprintf("%s is %s", id, state)})
				}
			}
			return ""
		}
		if state, ok := c.done[target]; ok {
			out = append(out, doneRef{target, fmt.Sprintf("%s is %s", l[1], state)})
			return ""
		}
		if strings.HasPrefix(target, backlogDir+"/") || strings.HasPrefix(target, milestoneDir+"/") {
			return ""
		}
		return match
	})
	for _, id := range cardRef.FindAllString(bare, -1) {
		if state, ok := c.done[id]; ok {
			out = append(out, doneRef{id, fmt.Sprintf("%s is %s", id, state)})
		}
	}
	return out
}

// maskTargets replaces each Markdown link target with spaces of equal byte
// length so offsets match s while words inside URLs cannot match prose.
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

// cardOfAnchor returns the card ID that an anchor of a card heading starts
// with, such as COR-104-T10 for cor-104-t10-video-convert-adopts-the-loop, or "".
func cardOfAnchor(anchor string) string {
	upper := strings.ToUpper(anchor)
	if id := cardRef.FindString(upper); strings.HasPrefix(upper, id) {
		return id
	}
	return ""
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
