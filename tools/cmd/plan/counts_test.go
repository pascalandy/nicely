package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The names of the model verification/claims/Claims.tla for each constant of
// counts.go.
var (
	countPhaseNames = []string{"prose", "seeking", "listing"}
	lineKindNames   = []string{"item", "indented", "blank", "intro", "other", "end"}
	countActNames   = []string{"keep", "count", "settle", "restart"}
)

// TestCountMovesAreTheModel proves that the table of the counter is the
// table that TLC checks: a change of either fails until both say the same.
func TestCountMovesAreTheModel(t *testing.T) {
	if len(countPhaseNames) != int(listing)+1 || len(lineKindNames) != int(endOfText)+1 || len(countActNames) != int(restart)+1 {
		t.Fatal("counts_test.go names each constant of counts.go: add the name of a new one")
	}
	spec, err := os.ReadFile(filepath.Join("..", "..", "..", "verification", "claims", "Claims.tla"))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)\nMoves == \{\n(.*?)\n\}\n`).FindSubmatch(spec)
	if block == nil {
		t.Fatal("Claims.tla defines no Moves")
	}
	row := regexp.MustCompile(`\[from \|-> "(\w+)", on \|-> "(\w+)", to \|-> "(\w+)", act \|-> "(\w+)"\]`)
	var model, code []string
	for _, r := range row.FindAllStringSubmatch(string(block[1]), -1) {
		model = append(model, strings.Join(r[1:], " "))
	}
	for _, m := range countMoves {
		code = append(code, strings.Join([]string{countPhaseNames[m.from], lineKindNames[m.on], countPhaseNames[m.to], countActNames[m.act]}, " "))
	}
	slices.Sort(model)
	slices.Sort(code)
	if !slices.Equal(model, code) || len(slices.Compact(slices.Clone(code))) != len(code) {
		t.Fatalf("the moves of counts.go and of Claims.tla differ.\ncounts.go:\n%s\nClaims.tla:\n%s", strings.Join(code, "\n"), strings.Join(model, "\n"))
	}
}

// A line of each kind, and the count of an intro line.
var sampleLines = []struct {
	text string
	kind lineKind
	want int
}{
	{"- a", itemLine, 0},
	{"  b", indentedLine, 0},
	{"", blankLine, 0},
	{"It has two parts:", introLine, 2},
	{"It has three parts:", introLine, 3},
	{"Some text.", otherLine, 0},
}

// staleCounts returns the problems of the counts of lines, read over the
// whole file at once, as Stale of Claims.tla defines them. After its count
// and any blank lines, a list starts at an item and continues through items,
// indented lines, and blank lines.
func staleCounts(file string, lines []string) []string {
	var out []string
	for i, line := range lines {
		kind, want := kindOf(line, line, false)
		if kind != introLine {
			continue
		}
		first := slices.IndexFunc(lines[i+1:], func(l string) bool {
			k, _ := kindOf(l, l, false)
			return k != blankLine
		})
		if first < 0 {
			continue
		}
		start := i + 1 + first
		if k, _ := kindOf(lines[start], lines[start], false); k != itemLine {
			continue
		}
		items := 0
		for j := start; j < len(lines); j++ {
			k, _ := kindOf(lines[j], lines[j], false)
			if k != itemLine && k != indentedLine && k != blankLine {
				break
			}
			if k == itemLine {
				items++
			}
		}
		if items > 0 && items != want {
			out = append(out, fmt.Sprintf("%s:%d: the sentence counts %d items, but its list holds %d. Write the count of the list, or drop the count", file, i+1, want, items))
		}
	}
	return out
}

// TestCounterTakesEachMove runs the docs check on each file of at most five
// lines of the kinds of sampleLines. The check must report the stale counts
// that staleCounts finds over the whole file. The files must take each move
// of the table, as the counter reads their lines.
func TestCounterTakesEachMove(t *testing.T) {
	taken := map[countMove]bool{}
	var files func(prefix []int)
	checked := 0
	files = func(prefix []int) {
		if len(prefix) > 0 {
			var lines []string
			at := prose
			for _, s := range prefix {
				lines = append(lines, sampleLines[s].text)
				m := nextCount(at, sampleLines[s].kind)
				taken[m], at = true, m.to
			}
			taken[nextCount(at, endOfText)] = true
			got := claims{}.check("x.md", strings.Join(lines, "\n"))
			if want := staleCounts("x.md", lines); !slices.Equal(got, want) {
				t.Fatalf("the check of %q gave %q, want %q", lines, got, want)
			}
			checked++
		}
		if len(prefix) == 5 {
			return
		}
		for s := range sampleLines {
			files(append(slices.Clip(prefix), s))
		}
	}
	files(nil)
	for _, m := range countMoves {
		if !taken[m] {
			t.Errorf("no file takes the move %s on %s", countPhaseNames[m.from], lineKindNames[m.on])
		}
	}
	if checked < 9000 {
		t.Fatalf("checked %d files, want each of the 9330", checked)
	}
}

// TestKindOfReadsEachSample keeps sampleLines true to kindOf, so that each
// file of TestCounterTakesEachMove holds the kinds that it names.
func TestKindOfReadsEachSample(t *testing.T) {
	for _, s := range sampleLines {
		if kind, want := kindOf(s.text, s.text, false); kind != s.kind || want != s.want {
			t.Errorf("kindOf(%q) = %s %d, want %s %d", s.text, lineKindNames[kind], want, lineKindNames[s.kind], s.want)
		}
	}
	if kind, _ := kindOf("It has two parts:", "It has two parts:", true); kind != otherLine {
		t.Error("a line of a fenced block or of a table counted a list")
	}
	if kind, _ := kindOf("  | a | b |", "  | a | b |", true); kind != indentedLine {
		t.Error("an indented table row broke a list")
	}
	if kind, _ := kindOf("The phase-two check reports:", "The phase-two check reports:", false); kind != otherLine {
		t.Error("a hyphenated compound counted a list")
	}
	if kind, _ := kindOf("Two writers share a buffer, and it prints:", "Two writers share a buffer, and it prints:", false); kind != otherLine {
		t.Error("a prior coordinate clause counted a list")
	}
	if kind, want := kindOf("The rename lands now, before M18, in two pull requests:", "The rename lands now, before M18, in two pull requests:", false); kind != introLine || want != 2 {
		t.Errorf("comma-separated intro gave %s %d, want intro 2", lineKindNames[kind], want)
	}
}
