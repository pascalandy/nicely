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
	countWord = regexp.MustCompile(`(?i)\b(two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty)\b`)
	bounded   = regexp.MustCompile(`(?i)\b(at most|at least|up to|more than|fewer than|less than|over|under|about|of|first|last|next|other)\s+$`)
	listItem  = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s`)
	waiting   = regexp.MustCompile(`(?i)\b(wait|waits|waiting|await|awaits|awaiting|upcoming|not yet)\b`)
	mdTarget  = regexp.MustCompile(`\]\([^)\s]*\)`)
	status    = regexp.MustCompile(`^Status:\s*(\S+)`)
)

var numbers = map[string]int{
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16,
	"seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20,
}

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
	var header []string
	var cnt counter
	note := func(p string) {
		if p != "" {
			problems = append(problems, p)
		}
	}
	for i, line := range strings.Split(text, "\n") {
		quiet := f.in(line)
		if !quiet {
			cells, _ := tableRow(line, &header)
			quiet = cells != nil
		}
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

// staleWaits reads prose, a line of file outside code. It returns a problem
// for each sentence that waits for a milestone, an item, or a card that is done.
func (c claims) staleWaits(file, prose string) []string {
	var problems []string
	for _, sentence := range sentences(prose) {
		if !waiting.MatchString(mdTarget.ReplaceAllString(sentence, "]")) {
			continue
		}
		var named []string
		for _, l := range mdLink.FindAllStringSubmatch(sentence, -1) {
			name, anchor, _ := strings.Cut(l[1], "#")
			target := file
			if name != "" {
				target = path.Clean(path.Join(path.Dir(file), name))
			}
			// A section of a Shipped item, such as its Later, can still wait.
			// A section that is a card is as done as that card.
			if id := cardOfAnchor(anchor); strings.HasPrefix(target, backlogDir+"/") && anchor != "" {
				if state, ok := c.done[id]; ok {
					named = append(named, fmt.Sprintf("%s is %s", id, state))
				}
				continue
			}
			if state, ok := c.done[target]; ok {
				named = append(named, fmt.Sprintf("%s is %s", l[1], state))
			}
		}
		for _, id := range cardRef.FindAllString(sentence, -1) {
			if state, ok := c.done[id]; ok {
				named = append(named, fmt.Sprintf("%s is %s", id, state))
			}
		}
		for _, n := range named {
			problems = append(problems, n+", but the sentence still waits for it. Say what it brought, or name what still waits")
		}
	}
	return problems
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
