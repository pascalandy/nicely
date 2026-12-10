package skill

import (
	"fmt"
	"slices"
	"strings"
)

// Each entry of the review test moves through phases to a verdict: a check
// of review.md, or a title that reviewCases or reviewExempt holds.
// nextCheck is the one function that moves it, through the table
// checkMoves. So the table alone decides which entry passes. A check that
// accepts what it must refuse is class K06 of the census.
// verification/review/Review.tla holds the same table, and TLC checks it.
type checkPhase uint8

const (
	listed      checkPhase = iota // an entry, before the test reads it
	owed                          // a check that runs a command owes its proof
	vetting                       // the test vets each command of a check with a case
	searching                     // the test runs the vetted searches on the planted provider
	inert                         // pass: a check that runs no command
	exempt                        // pass: an exemption with its reason
	proven                        // pass: the searches report each planted defect, and no look-alike
	orphan                        // fail: a case or an exemption names no check that runs a command
	doubled                       // fail: a check has a case and an exemption
	unproven                      // fail: a check runs a command with no case and no exemption
	refused                       // fail: a command is no vetted search, and nothing runs
	missed                        // fail: the searches miss a planted defect
	overreports                   // fail: the searches report a look-alike line
)

// checkEvent is what the test finds about an entry in a phase.
type checkEvent uint8

const (
	quiet        checkEvent = iota // a check of review.md with no command, case, or exemption
	stray                          // a case or an exemption, and no check of that title runs a command
	runs                           // a check of review.md runs a command
	exempted                       // an exemption with a reason, and no case
	cased                          // a case, and no exemption
	both                           // a case and an exemption
	unclaimed                      // no case, and no exemption with a reason
	rejected                       // vetSearch refuses a command
	vetted                         // vetSearch accepts each rg or awk command
	reported                       // the output holds each part of must, and no part of mustNot
	lost                           // the output misses a part of must, or must is empty
	overreported                   // the output holds a part of mustNot
)

type checkMove struct {
	from checkPhase
	on   checkEvent
	to   checkPhase
}

// checkMoves is the table of an entry.
var checkMoves = []checkMove{
	{listed, quiet, inert},
	{listed, stray, orphan},
	{listed, runs, owed},
	{owed, exempted, exempt},
	{owed, cased, vetting},
	{owed, both, doubled},
	{owed, unclaimed, unproven},
	{vetting, rejected, refused},
	{vetting, vetted, searching},
	{searching, reported, proven},
	{searching, lost, missed},
	{searching, overreported, overreports},
}

// nextCheck returns the phase that e moves an entry to from p, and false when
// the table has no such move.
func nextCheck(p checkPhase, e checkEvent) (checkPhase, bool) {
	for _, m := range checkMoves {
		if m.from == p && m.on == e {
			return m.to, true
		}
	}
	return p, false
}

// passes reports whether an entry that ends in p passes.
func passes(p checkPhase) bool { return p == inert || p == exempt || p == proven }

// verdict is where an entry ends, the events that led there, and why.
type verdict struct {
	title  string
	at     checkPhase
	events []checkEvent
	why    string
}

// reviewInput is what proveReview reads: the text of review.md, the glob of
// <client>, the root of the planted checkout, the cases, and the exemptions.
type reviewInput struct {
	review, glob, root string
	cases              map[string]reviewCase
	exempt             map[string]string
}

// proveReview returns the verdict of each entry of in, in a stable order.
func proveReview(in reviewInput) []verdict {
	commands, titles := map[string][]string{}, []string{}
	for line := range strings.Lines(in.review) {
		match := reviewCheck.FindStringSubmatch(strings.TrimRight(line, "\n"))
		if match == nil {
			continue
		}
		titles = append(titles, match[1])
		commands[match[1]] = append(commands[match[1]], extractReviewCommands(match[2])...)
	}
	for title := range in.cases {
		titles = append(titles, title)
	}
	for title := range in.exempt {
		titles = append(titles, title)
	}
	slices.Sort(titles)
	var out []verdict
	for _, title := range slices.Compact(titles) {
		out = append(out, in.prove(title, commands[title]))
	}
	return out
}

// prove moves the entry title through the table, with the commands of its
// check, and returns its verdict.
func (in reviewInput) prove(title string, commands []string) verdict {
	v := verdict{title: title, at: listed}
	move := func(e checkEvent, why string) {
		to, ok := nextCheck(v.at, e)
		if !ok {
			panic(fmt.Sprintf("checkMoves has no move from %d on %d", v.at, e))
		}
		v.at, v.events, v.why = to, append(v.events, e), why
	}
	want, isCase := in.cases[title]
	reason, isExempt := in.exempt[title]
	switch {
	case len(commands) > 0:
		move(runs, "")
	case isCase || isExempt:
		move(stray, "reviewCases or reviewExempt holds it, and no check of review.md of that title runs a command")
		return v
	default:
		move(quiet, "")
		return v
	}
	switch {
	case isCase && isExempt:
		move(both, "it has a case in reviewCases and an exemption in reviewExempt: keep one")
	case isExempt && reason != "":
		move(exempted, "")
	case isCase:
		move(cased, "")
	default:
		move(unclaimed, "it runs a command that no planted defect proves: add the defect to testdata/review and a case to reviewCases")
	}
	if v.at != vetting {
		return v
	}
	var searches []search
	for _, c := range commands {
		if c == "just gitleaks" {
			continue // reviewer-only check paired with an rg search
		}
		s, err := vetSearch(strings.NewReplacer("<client>", in.glob, "<TOOL>", "DEMO", "<tool>", "demo").Replace(c))
		if err != nil {
			move(rejected, fmt.Sprintf("it runs %q, which is no vetted search, so nothing ran: %v", c, err))
			return v
		}
		searches = append(searches, s)
	}
	move(vetted, "")
	var output strings.Builder
	for _, s := range searches {
		out, err := s.run(in.root)
		if err != nil {
			move(lost, fmt.Sprintf("a search failed: %v", err))
			return v
		}
		output.WriteString(out)
	}
	for _, part := range want.mustNot {
		if strings.Contains(output.String(), part) {
			move(overreported, fmt.Sprintf("it reports the right line %q. Its commands printed:\n%s", part, output.String()))
			return v
		}
	}
	for _, part := range want.must {
		if !strings.Contains(output.String(), part) {
			move(lost, fmt.Sprintf("it misses its planted defect %q. Its commands printed:\n%s", part, output.String()))
			return v
		}
	}
	if len(want.must) == 0 {
		move(lost, "its case names no planted defect in must")
		return v
	}
	move(reported, "")
	return v
}

// extractReviewCommands returns every command named in a check bullet,
// combining known command prefixes with any backtick span right after "Run".
func extractReviewCommands(body string) []string {
	var out []string
	add := func(cmd string) {
		if cmd != "" && !slices.Contains(out, cmd) {
			out = append(out, cmd)
		}
	}
	for _, c := range reviewCommand.FindAllStringSubmatch(body, -1) {
		add(c[1])
	}
	for _, m := range reviewRunCommand.FindAllStringSubmatch(body, -1) {
		add(m[1])
		add(m[2])
	}
	return out
}
