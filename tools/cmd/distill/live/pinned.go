package live

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

var revisionForm = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")

// PinnedPlan adds the cases and fixtures of the tested revision to the run settings of the workspace.
// The independent review approves that revision, so it approves what each assertion proves.
// An author cannot change an assertion after the review without a new revision.
func PinnedPlan(ctx context.Context, repo, tool string, p *Plan) error {
	file := "providers/" + tool + "/live.json"
	if len(p.Cases) != 0 || len(p.Fixtures) != 0 || len(p.Models) != 0 || len(p.Settings) != 0 || p.SysFS != "" || p.Limits != (Limits{}) {
		return fmt.Errorf("live.json: keep the cases, fixtures, models, settings, SysFS and limits in %s of the tested revision", file)
	}
	if !records.IsID(tool) || !revisionForm.MatchString(p.Build.Revision) {
		return fmt.Errorf("live.json: name the tested revision in Build")
	}
	data, err := gitRead(ctx, repo, "show", p.Build.Revision+":"+file).Output()
	if err != nil {
		return fmt.Errorf("%s: commit the live plan of the candidate", file)
	}
	pinned, err := decodePlan(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	p.Fixtures, p.Models, p.Limits, p.Settings, p.SysFS, p.Cases = pinned.Fixtures, pinned.Models, pinned.Limits, pinned.Settings, pinned.SysFS, pinned.Cases
	return nil
}

type pinnedPlan struct {
	Fixtures map[string][]byte
	Models   map[string]string
	Limits   Limits
	Settings []string
	SysFS    sysFolder `json:",omitempty"`
	Cases    []Case
}

// decodePlan reads the committed half of a plan and refuses any other field.
func decodePlan(data []byte) (pinnedPlan, error) {
	var pinned pinnedPlan
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&pinned)
	// One JSON value is the whole file: text after it would hide from every reader.
	if err == nil && decoder.Decode(&struct{}{}) != io.EOF {
		err = fmt.Errorf("unexpected content after the plan")
	}
	if err == nil {
		err = exactSysFS(data)
	}
	if err == nil {
		err = pinned.SysFS.check(pinned)
	}
	return pinned, err
}

// Scoped keeps the assertions of the selected jobs, so one committed plan serves each selection.
// An added assertion of a selected job stays: it must pass like the approved ones.
func Scoped(cases []Case, required map[string][]string) []Case {
	var kept []Case
	for _, c := range cases {
		scoped := c
		scoped.Assertions = nil
		for _, a := range c.Assertions {
			if _, selected := required[a.Job]; selected {
				scoped.Assertions = append(scoped.Assertions, a)
			}
		}
		if len(scoped.Assertions) > 0 {
			kept = append(kept, scoped)
		}
	}
	return kept
}
