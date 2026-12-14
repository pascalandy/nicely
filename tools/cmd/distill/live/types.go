// Package live checks approved assertions and build inputs before running a provider.
package live

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Binding comes from LoadAttempt and its approved inventory, never mutable progress declarations.
type Binding struct {
	Attempt, SelectionSHA256, Tool, Executable, Version string
	Required                                            map[string][]string
	Coverage                                            []inventory.Coverage
	Repository                                          string
}

// Plan describes work to execute. It cannot declare an observed result or successful test.
// Public runs derive source and sidecars from the local checkout HEAD. Caller-prepared source is rejected.
type Plan struct {
	Build               workspace.Build
	Go, Program, Filter string
	Fixtures            map[string][]byte
	Cases               []Case
}

type Case struct {
	ID         string
	Skip       bool
	Assertions []Assertion
}

type Assertion struct {
	Job, ID  string
	Args     []string
	Expected Outcome
}

// Fields compares top-level numeric and boolean JSON values. Text is excluded from portable receipts.
type Outcome struct {
	Exit   int
	Code   string
	Fields map[string]any
}

// Required rejects shared identities for distinct inventory effects, including implicit result IDs.
func Required(coverage []inventory.Coverage, selected []string) (map[string][]string, error) {
	required, effects := map[string][]string{}, map[string]string{}
	for _, c := range coverage {
		if !slices.Contains(selected, c.Job) || c.Target == "exclusion" {
			continue
		}
		id := c.Assertion
		if id == "" {
			id = c.Job
		}
		key, effect := c.Job+"/"+id, c.Target+"/"+c.Name
		if old, ok := effects[key]; ok && old != effect {
			return nil, fmt.Errorf("%s: distinct effects require distinct assertion IDs", key)
		}
		effects[key] = effect
		if !slices.Contains(required[c.Job], id) {
			required[c.Job] = append(required[c.Job], id)
		}
	}
	for _, job := range selected {
		if len(required[job]) == 0 {
			return nil, fmt.Errorf("%s: no assertions for selected job", job)
		}
	}
	return required, nil
}

var (
	digest      = regexp.MustCompile("^[0-9a-f]{64}$")
	fixtureName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]*$")
)

func validate(w *workspace.Workspace, b Binding, p Plan) error {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		return fmt.Errorf("live execution requires NCLY_DISTILL_LIVE=1")
	}
	if _, err := workspace.Open(w.Dir(), b.Attempt); err != nil {
		return err
	}
	entries, err := os.ReadDir(w.Target())
	if err != nil || len(entries) != 0 {
		return fmt.Errorf("owned target must be empty before live execution; inspect retained files")
	}
	if !records.IsID(b.Tool) || !records.IsID(b.Executable) || !digest.MatchString(b.SelectionSHA256) || b.Version == "" || len(b.Required) == 0 {
		return fmt.Errorf("live binding requires the approved selection, tool, version, and assertions")
	}
	for job, ids := range b.Required {
		if !records.IsID(job) || len(ids) == 0 {
			return fmt.Errorf("each scoped job requires assertions")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !records.IsID(id) || seen[id] {
				return fmt.Errorf("invalid scoped assertion ID")
			}
			seen[id] = true
		}
	}
	effects, err := approvedEffects(b)
	if err != nil {
		return err
	}
	seen, cases := map[string]bool{}, map[string]bool{}
	for _, c := range p.Cases {
		if !records.IsID(c.ID) || cases[c.ID] {
			return fmt.Errorf("invalid or duplicate case ID")
		}
		cases[c.ID] = true
		for _, a := range c.Assertions {
			key := a.Job + "/" + a.ID
			if !slices.Contains(b.Required[a.Job], a.ID) || seen[key] || len(a.Args) == 0 {
				return fmt.Errorf("%s: assertion must be unique and belong to the approved scope", key)
			}
			seen[key] = true
			if err := checkEffect(effects[key], a); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			if _, ok := p.Fixtures[a.Args[len(a.Args)-2]]; !ok || a.Args[len(a.Args)-1] != "--json" {
				return fmt.Errorf("%s: expected a named fixture and JSON output", key)
			}
		}
	}
	for name := range p.Fixtures {
		if !fixtureName.MatchString(name) {
			return fmt.Errorf("invalid fixture name")
		}
	}
	return nil
}

func safeLocal(b Binding, p Plan) error {
	if b.Tool != "qpdf" || b.Executable != "qpdf" {
		return fmt.Errorf("only approved local qpdf reads are supported")
	}
	trusted := false
	for _, path := range []string{"/usr/bin/qpdf", "/usr/local/bin/qpdf", "/opt/homebrew/bin/qpdf"} {
		if sameExecutable(p.Program, path) {
			trusted = true
		}
	}
	if !trusted {
		return fmt.Errorf("upstream executable is not the trusted local qpdf")
	}
	return nil
}

func sameExecutable(path, trusted string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	a, err := os.Stat(path)
	if err != nil || !a.Mode().IsRegular() || a.Mode()&0o111 == 0 {
		return false
	}
	b, err := os.Stat(trusted)
	return err == nil && os.SameFile(a, b)
}

// Coverage comes from the approved inventory, never from assertion names in the plan.
func approvedEffects(b Binding) (map[string]string, error) {
	effects := map[string]string{}
	for _, c := range b.Coverage {
		id := c.Assertion
		if id == "" {
			id = c.Job
		}
		if !slices.Contains(b.Required[c.Job], id) {
			continue
		}
		key := c.Job + "/" + id
		if c.Kind != "operation" || c.Target != "result" || c.Name != "" || len(c.Flags) != 0 || (c.Source != "page-count" && c.Source != "invalid-pdf") {
			return nil, fmt.Errorf("%s: unsupported approved operation/effect: %s/%s/%s", key, c.Source, c.Target, c.Name)
		}
		if old := effects[key]; old != "" && old != c.Source {
			return nil, fmt.Errorf("%s: ambiguous approved operation", key)
		}
		effects[key] = c.Source
	}
	for job, ids := range b.Required {
		for _, id := range ids {
			if effects[job+"/"+id] == "" {
				return nil, fmt.Errorf("%s/%s: missing approved operation/effect", job, id)
			}
		}
	}
	return effects, nil
}

func checkEffect(effect string, a Assertion) error {
	switch effect {
	case "page-count":
		pages, ok := a.Expected.Fields["pages"].(float64)
		if len(a.Args) == 4 && a.Args[0] == "inspect" && a.Args[1] == "page-count" && a.Expected.Exit == 0 && a.Expected.Code == "" && len(a.Expected.Fields) == 1 && ok && pages >= 0 && !math.IsInf(pages, 0) && pages == math.Trunc(pages) {
			return nil
		}
	case "invalid-pdf":
		if len(a.Args) == 3 && a.Args[0] == "check" && a.Expected.Exit == 2 && a.Expected.Code == "QPDF_INVALID_PDF" && len(a.Expected.Fields) == 0 {
			return nil
		}
	}
	return fmt.Errorf("assertion must exercise its approved operation with effect-specific output")
}
