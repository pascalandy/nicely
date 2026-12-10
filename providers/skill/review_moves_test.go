package skill

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The names of the model verification/review/Review.tla for each constant of
// review_verdict_test.go.
var (
	checkPhaseNames = []string{"listed", "owed", "vetting", "searching", "inert", "exempt", "proven", "orphan", "doubled", "unproven", "refused", "missed", "overreports"}
	checkEventNames = []string{"quiet", "stray", "runs", "exempted", "cased", "both", "unclaimed", "rejected", "vetted", "reported", "lost", "overreported"}
)

// TestCheckMovesAreTheModel proves that the table of the review test is the
// table that TLC checks: a change of either fails until both say the same.
func TestCheckMovesAreTheModel(t *testing.T) {
	if len(checkPhaseNames) != int(overreports)+1 || len(checkEventNames) != int(overreported)+1 {
		t.Fatal("review_moves_test.go names each constant of review_verdict_test.go: add the name of a new one")
	}
	spec, err := os.ReadFile(filepath.Join("..", "..", "verification", "review", "Review.tla"))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)\nMoves == \{\n(.*?)\n\}\n`).FindSubmatch(spec)
	if block == nil {
		t.Fatal("Review.tla defines no Moves")
	}
	row := regexp.MustCompile(`\[from \|-> "(\w+)", on \|-> "(\w+)", to \|-> "(\w+)"\]`)
	var model, code []string
	for _, r := range row.FindAllStringSubmatch(string(block[1]), -1) {
		model = append(model, strings.Join(r[1:], " "))
	}
	for _, m := range checkMoves {
		code = append(code, strings.Join([]string{checkPhaseNames[m.from], checkEventNames[m.on], checkPhaseNames[m.to]}, " "))
	}
	slices.Sort(model)
	slices.Sort(code)
	if !slices.Equal(model, code) || len(slices.Compact(slices.Clone(code))) != len(code) {
		t.Fatalf("the moves of review_verdict_test.go and of Review.tla differ.\ncode:\n%s\nReview.tla:\n%s", strings.Join(code, "\n"), strings.Join(model, "\n"))
	}
}

// entryFor returns the review, the cases, and the exemptions that make the
// test find each event of path, in order, for one entry titled "E". The
// planted checkout of the test holds providers/demo/a.txt.
func entryFor(path []checkEvent, pwned string) (review string, cases map[string]reviewCase, exempt map[string]string) {
	command := "rg -n 'PLANT' $P"
	var c reviewCase
	for _, e := range path {
		switch e {
		case rejected:
			command = "rg -n 'PLANT' $P; touch " + pwned
		case reported:
			c.must = []string{"a.txt:1:PLANT here"}
		case lost:
			c.must = []string{"a.txt:2:"}
		case overreported:
			c.must, c.mustNot = []string{"a.txt:1:PLANT here"}, []string{"PLANT"}
		}
	}
	cases, exempt = map[string]reviewCase{}, map[string]string{}
	for _, e := range path {
		switch e {
		case quiet:
			review = "- **E.** Read the client.\n"
		case runs:
			review = "- **E.** Run `" + command + "`. Expect no hit\n"
		case stray:
			cases["E"] = reviewCase{must: []string{"PLANT"}}
		case exempted:
			exempt["E"] = "it runs an installed ncly"
		case cased:
			cases["E"] = c
		case both:
			cases["E"], exempt["E"] = c, "it runs an installed ncly"
		}
	}
	return review, cases, exempt
}

// TestReviewTakesEachMove walks the table from listed to each verdict. For
// each path, it builds one entry whose events are those of the path, and
// runs proveReview on it. The entry must end where the path ends, after the
// same events, and pass only when hasProof says so. A refused command must
// not run.
func TestReviewTakesEachMove(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "providers", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "providers", "demo", "a.txt"), []byte("PLANT here\nthe right line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	taken := map[checkMove]bool{}
	var walk func(p checkPhase, path []checkEvent)
	walk = func(p checkPhase, path []checkEvent) {
		var outs []checkMove
		for _, m := range checkMoves {
			if m.from == p {
				outs = append(outs, m)
			}
		}
		if len(outs) == 0 {
			t.Run(strings.Join(eventNames(path), "/"), func(t *testing.T) {
				pwned := filepath.Join(t.TempDir(), "pwned")
				review, cases, exempt := entryFor(path, pwned)
				got := proveReview(reviewInput{review: review, root: root, cases: cases, exempt: exempt})
				if len(got) != 1 || got[0].at != p || !slices.Equal(got[0].events, path) {
					t.Fatalf("proveReview gave %+v, want one entry that ends in %s after %v", got, checkPhaseNames[p], eventNames(path))
				}
				if passes(got[0].at) != hasProof(path) {
					t.Fatalf("the entry of %v ends in %s, which passes = %v, but its proof says %v", eventNames(path), checkPhaseNames[p], passes(got[0].at), hasProof(path))
				}
				if _, err := os.Stat(pwned); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("a refused command ran: %v", err)
				}
			})
			return
		}
		for _, m := range outs {
			taken[m] = true
			walk(m.to, append(slices.Clip(path), m.on))
		}
	}
	walk(listed, nil)
	for _, m := range checkMoves {
		if !taken[m] {
			t.Errorf("no path takes the move %s on %s", checkPhaseNames[m.from], checkEventNames[m.on])
		}
	}
}

// hasProof reports whether the events of path prove an entry, apart from the
// table. As PassNeedsProof of Review.tla says, an entry has one of these
// proofs:
//
//   - no command, and nothing claims it
//   - an exemption with its reason, and no case
//   - a case whose vetted searches report each planted defect, and no
//     look-alike line
func hasProof(path []checkEvent) bool {
	for _, proof := range [][]checkEvent{{quiet}, {runs, exempted}, {runs, cased, vetted, reported}} {
		if slices.Equal(path, proof) {
			return true
		}
	}
	return false
}

func eventNames(path []checkEvent) []string {
	var out []string
	for _, e := range path {
		out = append(out, checkEventNames[e])
	}
	return out
}

// TestVetSearchRunsOnlyAReadOnlySearch proves that vetSearch gives rg and
// awk the arguments that bash would give them. It also proves that
// vetSearch refuses each command that could do more than search.
func TestVetSearchRunsOnlyAReadOnlySearch(t *testing.T) {
	for command, want := range map[string]search{
		`rg -n '^code\s*=' $P/manifest.toml`:                         {"rg", []string{"--no-config", "-n", "--regexp=^code\\s*=", "--", "providers/demo/manifest.toml"}, false},
		`rg -n '|' $P/manifest.toml`:                                 {"rg", []string{"--no-config", "-n", "--regexp=|", "--", "providers/demo/manifest.toml"}, false},
		`rg -n "|" $P/manifest.toml`:                                 {"rg", []string{"--no-config", "-n", "--regexp=|", "--", "providers/demo/manifest.toml"}, false},
		`rg -n -i "(key|token)\s*[:=]\s*[\"']\w" $P --glob '!*.md'`:  {"rg", []string{"--no-config", "-n", "-i", "--glob=!*.md", "--regexp=(key|token)\\s*[:=]\\s*[\"']\\w", "--", "providers/demo"}, false},
		`rg -o 'DEMO_[A-Z0-9_]+' $P | sort -u`:                       {"rg", []string{"--no-config", "-o", "--regexp=DEMO_[A-Z0-9_]+", "--", "providers/demo"}, true},
		`awk '/^\[/{exit} /^(domain|name)[ \t]*=/' $P/manifest.toml`: {"awk", []string{`/^\[/{exit} /^(domain|name)[ \t]*=/`, "providers/demo/manifest.toml"}, false},
	} {
		got, err := vetSearch(command)
		if err != nil || got.program != want.program || !slices.Equal(got.args, want.args) || got.unique != want.unique {
			t.Errorf("vetSearch(%q) = %+v, %v, want %+v", command, got, err, want)
		}
	}
	for _, command := range []string{
		"rg -n x $P; touch pwned", "rg -n x $P && touch pwned", "rg -n x $P > pwned", "rg -n x $P < /etc/passwd",
		"rg -n x $(touch pwned)", "rg -n x `touch pwned`", "rg -n x \"$(touch pwned)\"", "rg -n x $HOME", "rg -n x ${P}",
		"rg -n x $P | sh", "rg -n x $P | sort -u | sh", "rg --pre=sh x $P", "rg --pre sh x $P", "rg -z x $P",
		"rg -L x $P", "rg -n x /etc", "rg -n x ../..", "rg -n x $P/*", "rg -n x ~", "rg -n 'x", "rg -n x $P &",
		"awk 'BEGIN{system(\"touch pwned\")}' $P", "awk -f prog.awk $P", "sh -c 'touch pwned'", "rg -n x $P #",
		"rg -n x\\; touch pwned", "rg -n x $P\ntouch pwned", "rg", "| sort -u", "grep -n x $P",
	} {
		if s, err := vetSearch(command); err == nil {
			t.Errorf("vetSearch accepted %q as %+v", command, s)
		}
	}
}

// TestReviewDetectsUnsupportedRunCommand proves that a review bullet running
// an unallowlisted command fails as unproven or refused, never passes inert.
func TestReviewDetectsUnsupportedRunCommand(t *testing.T) {
	review := "- **Probe grep.** Run `grep -n foo $P`. Expect no hit\n"
	got := proveReview(reviewInput{review: review, root: t.TempDir()})
	if len(got) != 1 || got[0].at != unproven {
		t.Fatalf("unclaimed grep got %+v, want unproven", got)
	}
	got = proveReview(reviewInput{
		review: review,
		root:   t.TempDir(),
		cases:  map[string]reviewCase{"Probe grep": {must: []string{"foo"}}},
	})
	if len(got) != 1 || got[0].at != refused {
		t.Fatalf("cased grep got %+v, want refused", got)
	}
}
