// Package refresh compares two local snapshots on request, without changing records or running providers.
package refresh

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

type Request struct {
	Old, New                         fs.FS
	SelectionSHA256, InventorySHA256 string // Approved old selection and independently pinned new inventory.
	Access                           bool
	Evidence                         Evidence
}

type Report struct {
	Verdict, Reason, From, To string
	Selected                  []string
	Jobs                      map[string]Decision
}

type Decision struct {
	Status, Reason, PriorVersion string
	Diagnostic                   *Diagnostic
	Wave                         int
	Assertions                   map[string]string // Stable assertion ID to verified audit reference.
}

func pinned(files fs.FS, name, pin string) ([]byte, error) {
	data, err := fs.ReadFile(files, name)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != pin {
		return nil, fmt.Errorf("%s: restore the pinned file", name)
	}
	return data, nil
}

func invalid(ds []records.Diagnostic) error {
	for _, d := range ds {
		if d.Field == "format_version" || d.Field == "contract_version" {
			return fmt.Errorf("%s: %s requires explicit migration", d.File, d.Field)
		}
	}
	return fmt.Errorf("refresh: %v", ds)
}

func readInventory(files fs.FS, pin string) (inventory.Inventory, error) {
	data, err := pinned(files, "inventory.toml", pin)
	if err != nil {
		return inventory.Inventory{}, err
	}
	inv, ds := inventory.Decode("inventory.toml", data)
	if len(ds) != 0 {
		return inventory.Inventory{}, invalid(ds)
	}
	if ds := inv.VerifySources("inventory.toml", files); len(ds) != 0 {
		return inventory.Inventory{}, invalid(ds)
	}
	return inv, nil
}

type scope struct {
	old, next inventory.Inventory
	selected  []string
	progress  records.Progress
	binding   live.Binding
}

func load(r Request) (scope, error) {
	if r.Old == nil || r.New == nil {
		return scope{}, fmt.Errorf("refresh requires two local snapshots")
	}
	frozen, ds := selection.Freeze(r.Old, r.SelectionSHA256)
	if len(ds) != 0 {
		return scope{}, invalid(ds)
	}
	data, err := pinned(r.Old, "selection.toml", r.SelectionSHA256)
	if err != nil {
		return scope{}, err
	}
	sel, ds := records.DecodeSelection("selection.toml", data)
	if len(ds) != 0 {
		return scope{}, invalid(ds)
	}
	old, err := readInventory(r.Old, sel.InventorySHA256)
	if err != nil {
		return scope{}, err
	}
	next, err := readInventory(r.New, r.InventorySHA256)
	if err != nil {
		return scope{}, err
	}
	if old.Tool.PublicName != next.Tool.PublicName || old.Tool.Executable != next.Tool.Executable || old.Tool.Requested != next.Tool.Requested {
		return scope{}, fmt.Errorf("inventory.toml: restore original tool identity")
	}
	versions := next.ProgramVersions()
	if !maps.EqualFunc(old.ProgramVersions(), versions, func(string, string) bool { return true }) {
		return scope{}, fmt.Errorf("inventory.toml: restore the original second programs")
	}
	data, err = fs.ReadFile(r.Old, "progress.toml")
	if err != nil {
		return scope{}, fmt.Errorf("progress.toml: restore original record")
	}
	p, ds := records.DecodeProgress("progress.toml", data)
	if len(ds) != 0 {
		return scope{}, invalid(ds)
	}
	if p.FormatVersion == 0 {
		return scope{}, fmt.Errorf("progress.toml: legacy record requires migration")
	}
	if _, ds := frozen.Check(p, 0); len(ds) != 0 {
		return scope{}, invalid(ds)
	}
	selected := frozen.Expected(0)
	required, err := live.Required(old.Coverage, selected)
	if err != nil {
		return scope{}, fmt.Errorf("inventory.toml: correct the required assertion identities")
	}
	for _, ids := range required {
		for _, id := range ids {
			if !records.IsID(id) {
				return scope{}, fmt.Errorf("inventory.toml: invalid assertion ID")
			}
		}
	}
	b := live.Binding{
		Attempt: r.Evidence.Attempt, SelectionSHA256: r.SelectionSHA256, Tool: old.Tool.PublicName,
		Executable: old.Tool.Executable, Version: next.Tool.Version, Coverage: old.Coverage, Required: required, Programs: versions,
	}
	return scope{old, next, selected, p, b}, nil
}

// Compare never replaces the frozen selection, even when the original request was "all".
func Compare(r Request) (Report, error) {
	if !r.Access {
		return Report{Verdict: "blocked", Reason: "missing-access"}, nil
	}
	s, err := load(r)
	if err != nil {
		return Report{}, err
	}
	for _, receipt := range r.Evidence.Receipts {
		if receipt.FormatVersion != live.ReceiptFormatVersion || receipt.ContractVersion != 1 {
			return Report{}, fmt.Errorf("live receipt: incompatible format or contract requires migration")
		}
	}
	out := Report{Verdict: "widen", From: s.old.Tool.Version, To: s.next.Tool.Version, Selected: s.selected, Jobs: map[string]Decision{}}
	for _, row := range s.progress.Jobs {
		out.Jobs[row.ID] = Decision{Status: row.Status, Wave: row.Wave, PriorVersion: row.ToolVersion}
	}
	changes := differences(s.old, s.next)
	verified := 0
	for _, job := range s.old.Jobs {
		d := out.Jobs[job.ID]
		d.Reason = changes[job.ID]
		if d.Status == "" {
			d.Status = "missing"
		}
		if d.Status == "tested" {
			if d.Reason == "" {
				d.resolve(r.Evidence, s.binding, job.ID)
			}
			if d.Reason != "" {
				d.Status = "implemented"
			} else {
				verified++
			}
		}
		if d.Reason != "" {
			out.Verdict = "update"
		}
		out.Jobs[job.ID] = d
	}
	for _, job := range s.next.Jobs {
		if _, known := out.Jobs[job.ID]; !known {
			out.Jobs[job.ID] = Decision{Status: "missing", Reason: "added"}
		}
	}
	if verified != len(out.Selected) && out.Verdict == "widen" {
		out.Verdict, out.Reason = "update", "incomplete-selection"
	}
	return out, nil
}

type facts struct {
	job     inventory.Job
	links   map[string]inventory.Coverage
	sources map[string][2]string
}

func index(inv inventory.Inventory) map[string]facts {
	byID := map[string]facts{}
	sources := map[string][2]string{}
	for _, s := range inv.Sources {
		sources[s.ID] = [2]string{s.Kind, s.SHA256}
	}
	for _, job := range inv.Jobs {
		job.DependsOn = slices.Sorted(slices.Values(job.DependsOn))
		byID[job.ID] = facts{job, map[string]inventory.Coverage{}, map[string][2]string{}}
	}
	for _, c := range inv.Coverage {
		byID[c.Job].links[c.ID] = c
		byID[c.Job].sources[c.SourceID] = sources[c.SourceID]
	}
	return byID
}

func differences(old, next inventory.Inventory) map[string]string {
	before, after := index(old), index(next)
	reasons := map[string]string{}
	var visit func(string) string
	visit = func(id string) string {
		if reason, done := reasons[id]; done {
			return reason
		}
		a, b := before[id], after[id]
		switch {
		case b.job.ID == "":
			reasons[id] = "removed"
		case !reflect.DeepEqual(a.job, b.job):
			reasons[id] = "job-changed"
		case !reflect.DeepEqual(a.links, b.links):
			reasons[id] = "coverage-changed"
		case !reflect.DeepEqual(a.sources, b.sources):
			reasons[id] = "source-changed"
		default:
			reasons[id] = ""
			for _, dep := range a.job.DependsOn {
				if visit(dep) != "" {
					reasons[id] = "dependency-changed"
				}
			}
		}
		return reasons[id]
	}
	for id := range before {
		visit(id)
	}
	return reasons
}
