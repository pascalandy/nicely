// Package live checks approved assertions and build inputs before running a provider.
package live

import (
	"encoding/json"
	"errors"
	"fmt"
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
	// Programs maps each second program of the approved inventory to its version.
	Programs map[string]string
}

// Plan describes work to execute. It cannot declare an observed result or successful test.
// Public runs derive source and sidecars from the local checkout HEAD. Caller-prepared source is rejected.
// The workspace gives Build, Go, Program, Programs, ModelFiles and Filter. Programs maps a second program to its path.
// ModelFiles maps a model to its path. PinnedPlan reads Fixtures, Models, Limits, Settings and Cases from the tested revision.
type Plan struct {
	Build               workspace.Build
	Go, Program, Filter string
	Programs            map[string]string
	Fixtures            map[string][]byte
	// Models maps a large read-only input to its SHA-256.
	Models, ModelFiles map[string]string
	Limits             Limits
	// Settings names folders of /etc that the program reads. settingsDirs lists the ones that a plan can name.
	Settings []string
	Cases    []Case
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
	// Equal checks exact JSON values without storing raw response text in receipts.
	Equal map[string]json.RawMessage `json:",omitempty"`
}

// Fields compares top-level numeric and boolean JSON values. Text is excluded from portable receipts.
// Files compares named files and folders in the assertion folder after the command.
type Outcome struct {
	Exit   int
	Code   string
	Fields map[string]any
	Files  map[string]File `json:",omitempty"`
}

// File is the state of one file, or of one folder when its name ends with a slash. A folder has no Prefix, Same, or SHA256.
// Prefix holds the first bytes of a file in hexadecimal.
// Same means that the file still holds the bytes of the fixture with its name.
// SHA256 holds the full file digest in lowercase hexadecimal.
type File struct {
	Exists bool
	Prefix string `json:",omitempty"`
	Same   bool   `json:",omitempty"`
	SHA256 string `json:",omitempty"`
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
	// A program name may start with a digit, such as 7z. A provider name may not.
	// One dot, underscore or hyphen can join two parts, as in todo.sh. So the name is never a path or a hidden file.
	programName = regexp.MustCompile("^[a-z0-9]+([._-][a-z0-9]+)*$")
	digest      = regexp.MustCompile("^[0-9a-f]{64}$")
	// fixtureName is one part of a path. One dot or underscore can come first. Spaces and parentheses can only be inside or, for a parenthesis, last.
	fixtureName = regexp.MustCompile("^[._]?[A-Za-z0-9]([A-Za-z0-9._ ()-]*[A-Za-z0-9._()-])?$")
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
	if !records.IsID(b.Tool) || !programName.MatchString(b.Executable) || !digest.MatchString(b.SelectionSHA256) || b.Version == "" || len(b.Required) == 0 {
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
	if err := approvedScope(b); err != nil {
		return err
	}
	return validatePlan(p, b.Required)
}

func validatePlan(p Plan, required map[string][]string) error {
	if len(p.Cases) == 0 {
		return fmt.Errorf("plan needs at least one case")
	}
	for i, dir := range p.Settings {
		if slices.Contains(p.Settings[:i], dir) || !slices.Contains(settingsDirs, dir) {
			return fmt.Errorf("unknown settings %q", dir)
		}
	}
	seen, cases := map[string]bool{}, map[string]bool{}
	for _, c := range p.Cases {
		if !records.IsID(c.ID) || cases[c.ID] || len(c.Assertions) == 0 {
			return fmt.Errorf("invalid, empty or duplicate case")
		}
		cases[c.ID] = true
		for _, a := range c.Assertions {
			key := a.Job + "/" + a.ID
			// A plan can prove more than the approved IDs of a selected job, such as a refusal or a dry run.
			if _, selected := required[a.Job]; required != nil && !selected || !records.IsID(a.Job) || !records.IsID(a.ID) || seen[key] {
				return fmt.Errorf("%s: assertion must be unique and belong to a selected job", key)
			}
			seen[key] = true
			if err := checkAssertion(a, p.Fixtures); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if _, _, err := p.Limits.effective(); err != nil {
		return err
	}
	return errors.Join(checkFixtures(p.Fixtures), checkModels(p.Models, p.Fixtures, p.Cases))
}

// trustedDirs are the only folders that hold a program of the system.
// The Perl packages of Arch, such as exiftool, install their programs in vendor_perl.
var trustedDirs = []string{"/usr/bin", "/usr/local/bin", "/usr/bin/vendor_perl"}

// safeLocal accepts only the program that the system installed under the approved name.
func safeLocal(b Binding, p Plan) error { return installedIn(trustedDirs, b, p) }

func installedIn(dirs []string, b Binding, p Plan) error {
	if !programName.MatchString(b.Executable) {
		return fmt.Errorf("live binding requires the approved executable")
	}
	for _, dir := range dirs {
		if sameExecutable(p.Program, filepath.Join(dir, b.Executable)) {
			return nil
		}
	}
	return fmt.Errorf("upstream executable is not the trusted local %s", b.Executable)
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

// approvedScope requires an approved inventory effect behind every required assertion.
// The plan can name an assertion. It cannot add one to the scope.
func approvedScope(b Binding) error {
	backed := map[string]bool{}
	for _, c := range b.Coverage {
		id := c.Assertion
		if id == "" {
			id = c.Job
		}
		if c.Target != "exclusion" {
			backed[c.Job+"/"+id] = true
		}
	}
	for job, ids := range b.Required {
		for _, id := range ids {
			if !backed[job+"/"+id] {
				return fmt.Errorf("%s/%s: missing approved operation/effect", job, id)
			}
		}
	}
	return nil
}
