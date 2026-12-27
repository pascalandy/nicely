// Command plan validates documentation links, codes, typography, claims, decisions,
// rule indexes, and doc-truth parity.
// status counts the rules of each index by enforcer.
//
// plan status|check|audit <repository root>
// plan limits <repository root> [--base <ref>]
// plan translations <repository root> [--stamp <page>...]
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

const (
	milestoneDir = "docs/milestones"
	decisionDir  = "docs/explanation/decisions"
)

var frozenMilestones = []string{
	"M00-foundation.md", "M01-extension-host.md", "M02-sdk.md", "M03-describe.md",
	"M04-skill.md", "M05-doctor.md", "M06-auth.md", "M07-forms.md", "M08-grants.md",
	"M09-agent-profiles.md", "M10-agent-run.md", "M13-transcript.md",
	"M16-transcript-finish.md", "M17-inventory.md", "M18-extension-template.md", "M23-shared-domains.md",
}

// codeSections are the section titles whose tables define codes, under a Code
// or a Warning column. A title is "# " in a part of a split doc, and "## " in
// a whole one.
var codeSections = []string{"Error codes", "Warning codes", "Codes"}

// exampleCode is the one code that a doc may name without a source.
const exampleCode = "FLEET_HOST_DOWN"

// plainForms maps each character that prose avoids to what to write instead.
var plainForms = map[rune]string{
	'\u2014': "a colon, a comma, or two sentences",
	'\u2018': "a straight quote",
	'\u2019': "a straight quote",
	'\u201C': "a straight quote",
	'\u201D': "a straight quote",
}

var (
	decisionName = regexp.MustCompile(`^(D\d{3})-[a-z0-9-]+\.md$`)
	codeShape    = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	codeAfter    = regexp.MustCompile("\\b[Cc]ode `([^`]+)`")
	envelope     = regexp.MustCompile(`"(?:errors|warnings)"\s*:\s*\\?\[`)
	jsonCode     = regexp.MustCompile(`"code"\s*:\s*"([^"]*)"`)
	codeSpan     = regexp.MustCompile("`([^`]+)`")
	mdLink       = regexp.MustCompile(`\]\(([^)\s]+)\)`)
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "plan:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "limits" {
		return runLimits(args[1:])
	}
	if len(args) > 0 && args[0] == "audit" {
		return runAudit(args[1:], out)
	}
	if len(args) > 0 && args[0] == "translations" {
		return runTranslations(args[1:], out)
	}
	if len(args) != 2 || !slices.Contains([]string{"status", "check"}, args[0]) {
		return errors.New("usage: plan status|check|audit <repository root>")
	}
	root := args[1]
	var (
		indexes  []ruleIndex
		problems []string
		err      error
	)
	if args[0] == "check" {
		indexes, problems, err = checkAll(root)
	} else {
		indexes, problems, err = ruleIndexes(root)
	}
	if err != nil {
		return err
	}
	var output strings.Builder
	switch {
	case len(problems) > 0:
		output.WriteString(strings.Join(problems, "\n") + "\n")
	case args[0] == "status":
		ruleStatus(&output, indexes)
	default:
		output.WriteString("the docs pass every check\n")
	}
	if _, err := io.WriteString(out, output.String()); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problems in the docs; fix them as each line says", len(problems))
	}
	return nil
}

// checkAll runs every documentation, rule-index, milestone, decision, and truth check.
func checkAll(root string) ([]ruleIndex, []string, error) {
	indexes, problems, err := ruleIndexes(root)
	if err != nil {
		return nil, nil, err
	}
	codes, err := knownCodes(root)
	if err != nil {
		return nil, nil, err
	}
	c := newClaims(root)
	broken, err := checkDocs(root, codes, c)
	if err != nil {
		return nil, nil, err
	}
	problems = append(problems, broken...)
	problems = append(problems, checkMilestones(root)...)
	problems = append(problems, checkDecisions(root)...)
	truthProblems, err := checkDocTruth(root)
	if err != nil {
		return nil, nil, err
	}
	problems = append(problems, truthProblems...)
	return indexes, problems, nil
}

// checkMilestones refuses any Markdown file outside the 16 frozen milestones.
func checkMilestones(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, milestoneDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []string{err.Error()}
	}
	var problems []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		if e.Name() != "README.md" && !slices.Contains(frozenMilestones, e.Name()) {
			problems = append(problems, milestoneDir+"/"+e.Name()+": only the 16 frozen milestone files may remain")
		}
	}
	return problems
}

// checkProse reports undeclared codes in explicit roles and banned typography.
func checkProse(file, text string, codes map[string]bool) []string {
	var problems []string
	code := func(n int, value string) {
		if codeShape.MatchString(value) && !codes[value] {
			problems = append(problems, fmt.Sprintf("%s:%d: no code table or fixture manifest defines the code %s", file, n, value))
		}
	}
	var header, block []string
	var reader markdown.Reader
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		n := i + 1
		l := reader.Next(line)
		if l.Kind != markdown.Prose {
			switch l.Kind {
			case markdown.Open:
				block, header = nil, nil
			case markdown.Close:
				envelopeCodes(strings.Join(block, "\n"), n-len(block), code)
				block = nil
			default:
				block = append(block, line)
			}
			continue
		}
		envelopeCodes(line, n, code)
		for _, m := range codeAfter.FindAllStringSubmatch(line, -1) {
			code(n, m[1])
		}
		prose := []string{line}
		if cells, isHeader := tableRow(line, &header); cells != nil {
			prose = nil
			for i, cell := range cells {
				if !isHeader && i < len(header) && header[i] == "Code" {
					for _, c := range cellCodes(cell) {
						code(n, c)
					}
				}
				if cell != "\u2014" {
					prose = append(prose, cell)
				}
			}
		}
		for _, p := range prose {
			for _, r := range codeSpan.ReplaceAllString(p, "") {
				if plain, ok := plainForms[r]; ok {
					problems = append(problems, fmt.Sprintf("%s:%d: the prose holds %c (U+%04X): write %s", file, n, r, r, plain))
				}
			}
		}
	}
	// A block that the file never closes runs to its end, as CommonMark says.
	if len(block) > 0 {
		envelopeCodes(strings.Join(block, "\n"), len(lines)-len(block)+1, code)
	}
	return problems
}

// envelopeCodes checks each "code" inside an "errors" or "warnings" array.
func envelopeCodes(chunk string, first int, code func(int, string)) {
	for _, loc := range envelope.FindAllStringIndex(chunk, -1) {
		end, depth, quoted := len(chunk), 0, false
	scan:
		for i := loc[1] - 1; i < len(chunk); i++ {
			switch c := chunk[i]; {
			case quoted && c == '\\':
				i++
			case c == '"':
				quoted = !quoted
			case quoted:
			case c == '[':
				depth++
			case c == ']':
				if depth--; depth == 0 {
					end = i
					break scan
				}
			}
		}
		for _, m := range jsonCode.FindAllStringSubmatchIndex(chunk[loc[1]:end], -1) {
			at := loc[1] + m[2]
			code(first+strings.Count(chunk[:at], "\n"), chunk[at:loc[1]+m[3]])
		}
	}
}

// table aligns rows in columns two spaces apart, after indent.
func table(indent string, rows [][]string) string {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len(cell))
		}
	}
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(indent)
		for i, cell := range row {
			if i == len(row)-1 {
				b.WriteString(cell + "\n")
			} else {
				b.WriteString(cell + strings.Repeat(" ", widths[i]-len(cell)+2))
			}
		}
	}
	return b.String()
}
