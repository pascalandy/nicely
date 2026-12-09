package main

import (
	"fmt"
	"strings"
)

// A counter reads the count claims of one file, line by line, such as "has
// twelve recipes:" above its list. nextCount is the one function that moves
// it from phase to phase, through the table countMoves. A count that its list
// contradicts is class N26 of the census: at the parent of 301ac4b4, a
// contract counted eleven recipes above twelve.
// verification/claims/Claims.tla holds the same table, and TLC checks it.
type countPhase uint8

const (
	// prose: no count claim is open.
	prose countPhase = iota
	// listing: a line counted the items of the list below it, and that list
	// runs, or waits for its first item.
	listing
	// gap: a blank line, after which only an item continues the list.
	gap
)

// lineKind is the kind of a line, as a counter reads it.
type lineKind uint8

const (
	itemLine     lineKind = iota // a top-level item: "- a" or "1. a"
	indentedLine                 // the next line of an item, indented
	blankLine                    // an empty line
	introLine                    // prose that counts the items of the list below it
	otherLine                    // any other line, such as prose, a table row, or a fence
	endOfText                    // the end of the file
)

// countAct is what a move does to the open claim.
type countAct uint8

const (
	keep    countAct = iota
	count            // the list holds one more item
	settle           // the list ends: compare its items with the count
	restart          // the list ends, and this line opens a new claim
)

type countMove struct {
	from countPhase
	on   lineKind
	to   countPhase
	act  countAct
}

// countMoves is the table of a counter: one row for each phase and kind.
var countMoves = []countMove{
	{prose, itemLine, prose, keep},
	{prose, indentedLine, prose, keep},
	{prose, blankLine, prose, keep},
	{prose, introLine, listing, restart},
	{prose, otherLine, prose, keep},
	{prose, endOfText, prose, keep},
	{listing, itemLine, listing, count},
	{listing, indentedLine, listing, keep},
	{listing, blankLine, gap, keep},
	{listing, introLine, listing, restart},
	{listing, otherLine, prose, settle},
	{listing, endOfText, prose, settle},
	{gap, itemLine, listing, count},
	{gap, indentedLine, prose, settle},
	{gap, blankLine, gap, keep},
	{gap, introLine, listing, restart},
	{gap, otherLine, prose, settle},
	{gap, endOfText, prose, settle},
}

// nextCount returns the move of the table for a line of kind k in phase p.
// The table has a row for each pair, so it never fails.
func nextCount(p countPhase, k lineKind) countMove {
	for _, m := range countMoves {
		if m.from == p && m.on == k {
			return m
		}
	}
	panic(fmt.Sprintf("plan: countMoves has no row for phase %d and kind %d", p, k))
}

// counter is the open count claim of a file: the line that counts, its
// count, and the items of its list so far.
type counter struct {
	at              countPhase
	line, want, got int
}

// read moves the counter on line n of kind k. want is the count of an intro
// line. read returns a problem when the move ends a list that holds items,
// but not as many as its line counts. A count with no list is no claim.
func (c *counter) read(file string, n int, k lineKind, want int) string {
	m := nextCount(c.at, k)
	var problem string
	if (m.act == settle || m.act == restart) && c.got > 0 && c.got != c.want {
		problem = fmt.Sprintf("%s:%d: the sentence counts %d items, but its list holds %d. Write the count of the list, or drop the count", file, c.line, c.want, c.got)
	}
	switch m.act {
	case count:
		c.got++
	case settle:
		c.line, c.want, c.got = 0, 0, 0
	case restart:
		c.line, c.want, c.got = n, want, 0
	}
	c.at = m.to
	return problem
}

// kindOf returns the kind of line, and the count of an intro line. prose is
// the line without its code spans. A line of a fenced block or of a table,
// as quiet says, is never an intro line. An intro line ends with a colon,
// and its last sentence holds one count word with no bound before it, such
// as "at most".
func kindOf(line, prose string, quiet bool) (lineKind, int) {
	text := strings.TrimSpace(prose)
	switch {
	case listItem.MatchString(line):
		return itemLine, 0
	case strings.HasPrefix(line, " "), strings.HasPrefix(line, "\t"):
		return indentedLine, 0
	case strings.TrimSpace(line) == "":
		return blankLine, 0
	case quiet || !strings.HasSuffix(text, ":"):
		return otherLine, 0
	}
	if cut := strings.LastIndex(text, ". "); cut >= 0 {
		text = text[cut+2:]
	}
	found := countWord.FindAllStringSubmatchIndex(text, -1)
	if len(found) != 1 || bounded.MatchString(text[:found[0][0]]) {
		return otherLine, 0
	}
	return introLine, numbers[strings.ToLower(text[found[0][2]:found[0][3]])]
}
