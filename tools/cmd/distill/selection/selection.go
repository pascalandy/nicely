// Package selection checks mutable progress against an independently approved scope.
package selection

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

const (
	inventoryFile = "inventory.toml"
	selectionFile = "selection.toml"
	progressFile  = "progress.toml"
)

type Frozen struct {
	digest   string
	sources  []inventory.Source
	jobs     map[string]inventory.Job
	coverage map[string][]inventory.Coverage
	selected map[string]int
	order    []string
	waves    []records.Wave
}

// FreezePinned reads the candidate's independent decision fingerprint and validates its files.
func FreezePinned(files fs.FS) (*Frozen, []records.Diagnostic) {
	pin, err := fs.ReadFile(files, "selection.sha256")
	if err != nil {
		message := "cannot read decision fingerprint"
		if errors.Is(err, fs.ErrNotExist) {
			message = "missing independent decision fingerprint"
		}
		return nil, []records.Diagnostic{{File: "selection.sha256", Field: "selection", Message: records.ReadError(err, message)}}
	}
	return Freeze(files, strings.TrimSpace(string(pin)))
}

// Digest returns the independently pinned selection fingerprint.
func (f *Frozen) Digest() string { return f.digest }

// Freeze reads provider-relative files. The caller supplies the decision digest from outside mutable progress.
func Freeze(files fs.FS, approvedSHA256 string) (*Frozen, []records.Diagnostic) {
	data, err := fs.ReadFile(files, selectionFile)
	if err != nil {
		return nil, []records.Diagnostic{{File: selectionFile, Field: "record", Message: records.ReadError(err, "cannot read frozen selection")}}
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != approvedSHA256 {
		return nil, []records.Diagnostic{{File: selectionFile, Field: "record", Message: "selection differs from the approved fingerprint"}}
	}
	s, ds := records.DecodeSelection(selectionFile, data)
	if len(ds) != 0 {
		return nil, ds
	}
	source, err := fs.ReadFile(files, inventoryFile)
	if err != nil {
		return nil, []records.Diagnostic{{File: inventoryFile, Field: "record", Message: records.ReadError(err, "cannot read inventory")}}
	}
	if fmt.Sprintf("%x", sha256.Sum256(source)) != s.InventorySHA256 {
		return nil, []records.Diagnostic{{File: selectionFile, Field: "inventory_sha256", Message: "inventory differs from the frozen fingerprint"}}
	}
	inv, ds := inventory.Decode(inventoryFile, source)
	if len(ds) != 0 {
		return nil, ds
	}
	if ds := inv.VerifySources(inventoryFile, files); len(ds) != 0 {
		return nil, ds
	}

	f := &Frozen{digest: approvedSHA256, sources: inv.Sources, jobs: make(map[string]inventory.Job), selected: make(map[string]int), waves: s.Waves, coverage: make(map[string][]inventory.Coverage)}
	for _, c := range inv.Coverage {
		f.coverage[c.Job] = append(f.coverage[c.Job], c)
	}
	for _, j := range inv.Jobs {
		f.jobs[j.ID] = j
		f.order = append(f.order, j.ID)
	}
	first := s.Waves[0].ID
	for i, w := range s.Waves {
		first = min(first, w.ID)
		for _, id := range w.Selected {
			if j, ok := f.jobs[id]; !ok || j.Reason != "" {
				ds = append(ds, records.Diagnostic{File: selectionFile, Field: fmt.Sprintf("waves[%d].selected", i), Job: id, Message: "selected job is absent or excluded from inventory"})
			}
			f.selected[id] = w.ID
		}
	}
	if strings.TrimSpace(s.Request) == "all" {
		for _, j := range inv.Jobs {
			if j.Reason == "" && f.selected[j.ID] != first {
				ds = append(ds, records.Diagnostic{File: selectionFile, Field: "waves", Job: j.ID, Message: "all requires every eligible job in the first wave"})
			}
		}
	}
	ds = append(ds, f.dependencies()...)
	if len(ds) != 0 {
		return nil, ds
	}
	return f, nil
}

// A dependency chain can pass through an unselected command before reaching an internal job.
func (f *Frozen) dependencies() []records.Diagnostic {
	var ds []records.Diagnostic
	seen := map[string]int{}
	var visit func(string, int)
	visit = func(id string, wave int) {
		if previous, ok := seen[id]; ok && previous <= wave {
			return
		}
		seen[id] = wave
		job := f.jobs[id]
		if job.Class == "internal" && (f.selected[id] == 0 || f.selected[id] > wave) {
			ds = append(ds, records.Diagnostic{File: selectionFile, Field: "waves", Job: id, Message: fmt.Sprintf("internal dependency required by wave %d", wave)})
		}
		for _, dep := range job.DependsOn {
			visit(dep, wave)
		}
	}
	for _, w := range f.waves {
		for _, id := range w.Selected {
			visit(id, w.ID)
		}
	}
	return ds
}

// Locations returns the set of source paths pinned by this selection.
func (f *Frozen) Locations() map[string]bool {
	locations := map[string]bool{}
	for _, s := range f.sources {
		locations[s.Location] = true
	}
	return locations
}

// Coverage returns inventory effects for the selected jobs.
func (f *Frozen) Coverage() []inventory.Coverage {
	var rows []inventory.Coverage
	for _, id := range f.Expected(0) {
		rows = append(rows, f.coverage[id]...)
	}
	return rows
}

// Expected lists selected IDs through the given wave, or through all waves for zero.
func (f *Frozen) Expected(through int) []string {
	var ids []string
	for _, id := range f.order {
		if wave := f.selected[id]; wave != 0 && (through == 0 || wave <= through) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Tested counts matching declarations only. Independent execution evidence determines readiness.
type Report struct {
	Expected, Tested         int
	Missing, Added, Excluded []string
}

// Check compares a decoded progress record with the frozen scope. Unfinished jobs alone are valid.
func (f *Frozen) Check(progress records.Progress, through int) (Report, []records.Diagnostic) {
	expected := f.Expected(through)
	report := Report{Expected: len(expected)}
	for _, id := range f.order {
		if f.jobs[id].Reason != "" {
			report.Excluded = append(report.Excluded, id)
		}
	}
	if through != 0 && !slices.ContainsFunc(f.waves, func(w records.Wave) bool { return w.ID == through }) {
		return report, []records.Diagnostic{{File: selectionFile, Field: "waves", Message: "unknown wave"}}
	}
	if progress.SelectionSHA256 != f.digest {
		report.Missing = expected
		return report, []records.Diagnostic{{File: progressFile, Field: "selection_sha256", Message: "progress does not match the approved selection"}}
	}
	var ds []records.Diagnostic
	tested := map[string]bool{}
	for i, row := range progress.Jobs {
		issue := func(field, message string) {
			ds = append(ds, records.Diagnostic{File: progressFile, Field: fmt.Sprintf("jobs[%d].%s", i, field), Job: row.ID, Message: message})
		}
		job, known := f.jobs[row.ID]
		wave := f.selected[row.ID]
		switch {
		case !known:
			report.Added = append(report.Added, row.ID)
			issue("id", "job is not in inventory")
		case row.Reason != job.Reason || row.Quote != job.Quote:
			issue("reason", "exclusion differs from inventory")
		case row.Class != "" && row.Class != job.Class:
			issue("class", "job class differs from inventory")
		case row.Wave != 0 && row.Wave != wave:
			if wave == 0 {
				report.Added = append(report.Added, row.ID)
			}
			issue("wave", "job does not belong to this wave")
		case !slices.ContainsFunc(f.coverage[row.ID], func(c inventory.Coverage) bool {
			return c.Source == row.Source && slices.Equal(c.Flags, row.Flags)
		}):
			issue("source", "source and ordered flags do not match this inventory job")
		case row.Status == "tested" && wave != 0 && row.Wave == wave:
			tested[row.ID] = true
		}
	}
	for _, id := range expected {
		if tested[id] {
			report.Tested++
		} else {
			report.Missing = append(report.Missing, id)
		}
	}
	return report, ds
}
