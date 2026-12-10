package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	countWord  = regexp.MustCompile(`(?i)\b(two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty)\b`)
	bounded    = regexp.MustCompile(`(?i)\b(at most|at least|up to|more than|fewer than|less than|over|under|about|of|first|last|next|other|every|each)\s+$`)
	labelWord  = regexp.MustCompile(`(?i)\b(step|phase|stage|part|level|round|section|version|layer|tier|chapter|case|option|mode|pass|wave|item|card|rule|check|test|line|row|column|number|table|figure)\s+$`)
	unitWord   = regexp.MustCompile(`(?i)^\s+(seconds?|milliseconds?|microseconds?|minutes?|hours?|days?|weeks?|months?|years?|ms|bytes?|kilobytes?|megabytes?|tokens?|percent|times|edits?)\b`)
	clauseCut  = regexp.MustCompile(`(?i)(?:;\s*|,\s+(?:and|but|so|yet|while|whereas|then)\s+)`)
	leadClause = regexp.MustCompile(`(?i)^(?:if|when|whenever|while|after|before|until|unless|once|because|since|although|though|where|during|within|for|with|without|using|given|between|among|across)\b[^,]*,\s*`)
	subClause  = regexp.MustCompile(`(?i)\b(if|when|whenever|while|after|before|until|unless|once|because|since|although|though|where|during|within)\b`)
	nextWord   = regexp.MustCompile(`^\s+[A-Za-z]`)
	listItem   = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s`)
)

var numbers = map[string]int{
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16,
	"seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20,
}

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
	// seeking: a line counted the list below it, waiting for its first item.
	seeking
	// listing: the list has started, and items, indented blocks, or blank lines keep it open.
	listing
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
	{prose, introLine, seeking, restart},
	{prose, otherLine, prose, keep},
	{prose, endOfText, prose, keep},
	{seeking, itemLine, listing, count},
	{seeking, indentedLine, prose, settle},
	{seeking, blankLine, seeking, keep},
	{seeking, introLine, seeking, restart},
	{seeking, otherLine, prose, settle},
	{seeking, endOfText, prose, settle},
	{listing, itemLine, listing, count},
	{listing, indentedLine, listing, keep},
	{listing, blankLine, listing, keep},
	{listing, introLine, seeking, restart},
	{listing, otherLine, prose, settle},
	{listing, endOfText, prose, settle},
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
// the line without its code spans. A line of a table, as quiet says, is
// never an intro line. An intro line ends with a colon, and its final main
// clause holds one standalone count word that names list items.
func kindOf(line, prose string, quiet bool) (lineKind, int) {
	if quiet {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			return indentedLine, 0
		}
		return otherLine, 0
	}
	text := strings.TrimSpace(prose)
	switch {
	case listItem.MatchString(line):
		return itemLine, 0
	case strings.HasPrefix(line, " "), strings.HasPrefix(line, "\t"):
		return indentedLine, 0
	case strings.TrimSpace(line) == "":
		return blankLine, 0
	case !strings.HasSuffix(text, ":"):
		return otherLine, 0
	}
	if want, ok := introCount(text); ok {
		return introLine, want
	}
	return otherLine, 0
}

// introCount reads a demonstrable list count from a colon-ending prose line.
// It uses the final main clause, strips link targets and leading conditions,
// and ignores hyphenated compounds, labels, bounds, and measurement units.
func introCount(text string) (int, bool) {
	parts := sentences(mdTarget.ReplaceAllString(text, "]"))
	clause := strings.TrimSpace(parts[len(parts)-1])
	if cuts := clauseCut.FindAllStringIndex(clause, -1); len(cuts) > 0 {
		clause = strings.TrimSpace(clause[cuts[len(cuts)-1][1]:])
	}
	for loc := leadClause.FindStringIndex(clause); loc != nil; loc = leadClause.FindStringIndex(clause) {
		clause = clause[loc[1]:]
	}
	var found [][2]int
	for _, m := range countWord.FindAllStringSubmatchIndex(clause, -1) {
		if m[0] > 0 && clause[m[0]-1] == '-' || clause[m[1]] == '-' {
			continue
		}
		found = append(found, [2]int{m[2], m[3]})
	}
	if len(found) != 1 {
		return 0, false
	}
	start, end := found[0][0], found[0][1]
	before, after := clause[:start], clause[end:]
	if !nextWord.MatchString(after) || unitWord.MatchString(after) {
		return 0, false
	}
	if bounded.MatchString(before) || labelWord.MatchString(before) {
		return 0, false
	}
	segBefore := before
	if comma := strings.LastIndex(before, ","); comma >= 0 {
		segBefore = before[comma+1:]
	}
	if subClause.MatchString(segBefore) {
		return 0, false
	}
	return numbers[strings.ToLower(clause[start:end])], true
}
