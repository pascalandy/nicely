package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/tools/cmd/distill/finish"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

type regularFiles struct{ root *os.Root }

func (f regularFiles) Open(name string) (fs.File, error) { return f.root.Open(name) }
func (f regularFiles) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	// Git stores no file below a link or below another repository, so each folder on the way is a plain folder.
	for i, r := range name {
		if r != '/' {
			continue
		}
		folder, err := f.root.Lstat(name[:i])
		if err != nil {
			return nil, err
		}
		if _, err := f.root.Lstat(name[:i] + "/.git"); !folder.IsDir() || err == nil {
			return nil, fmt.Errorf("%s: %w", name, records.ErrRegularFile)
		}
	}
	info, err := f.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: %w", name, records.ErrRegularFile)
	}
	return f.root.ReadFile(name)
}

type result struct {
	Tool        string               `json:"tool"`
	Legacy      bool                 `json:"legacy"`
	Expected    int                  `json:"expected"`
	Declared    int                  `json:"declared"`
	Planned     int                  `json:"planned"`
	Verified    int                  `json:"verified"`
	Tested      int                  `json:"tested"`
	Missing     []string             `json:"missing,omitempty"`
	Added       []string             `json:"added,omitempty"`
	Excluded    []string             `json:"excluded,omitempty"`
	Ready       bool                 `json:"ready"`
	Diagnostics []records.Diagnostic `json:"diagnostics,omitempty"`
}

// Discover from intake as well as progress so a deleted progress file cannot hide its provider.
func checkProviders(parent, tool string) ([]result, error) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, err
	}
	var results []result
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || (name != tool && tool != "--all") {
			continue
		}
		dir := filepath.Join(parent, name)
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		known, versioned, built, inventory := false, false, false, false
		for _, f := range files {
			switch f.Name() {
			case "manifest.toml":
				built = true
			case "intake.toml", "progress.toml":
				known = true
			case "inventory.toml":
				inventory, versioned = true, true
			case "selection.toml", "selection.sha256":
				versioned = true
			}
		}
		if !known && !versioned {
			continue
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		r := checkRecord(name, regularFiles{root}, versioned, built)
		if built && inventory {
			if err := finish.ClientBoundary(dir, name); err != nil {
				r.Diagnostics = append(r.Diagnostics, records.Diagnostic{File: "client", Field: "client_boundary", Message: err.Error()})
			}
		}
		// Finish checks the registration last, after live proof. A provider that never gets there still needs it.
		// Records alone need none yet: the graph keeps a candidate until a provider exists.
		if file, err := finish.Registered(filepath.Dir(parent), name, ""); built && err != nil {
			r.Diagnostics = append(r.Diagnostics, records.Diagnostic{File: file, Field: "registration", Message: err.Error()})
		}
		results = append(results, r)
		if err := root.Close(); err != nil {
			return nil, err
		}
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no distillation records for %q", tool)
	}
	return results, nil
}

func checkRecord(name string, files fs.FS, versioned, built bool) result {
	r := result{Tool: name}
	invalid := func(file, field, msg string) result {
		r.Diagnostics = []records.Diagnostic{{File: file, Field: field, Message: msg}}
		return r
	}
	data, err := fs.ReadFile(files, "progress.toml")
	if err != nil {
		return invalid("progress.toml", "record", records.ReadError(err, "cannot read provider progress"))
	}
	p, ds := records.DecodeProgress("progress.toml", data)
	if len(ds) > 0 {
		r.Diagnostics = ds
		return r
	}
	if p.FormatVersion == 0 {
		if versioned || built {
			return invalid("progress.toml", "format_version", "legacy progress cannot replace versioned progress")
		}
		r.Legacy = true
		r.Diagnostics = records.CheckIntake(files, nil)
		return r
	}
	frozen, ds := selection.FreezePinned(files)
	if len(ds) > 0 {
		r.Diagnostics = ds
		return r
	}
	report, ds := frozen.Check(p, 0)
	r.Expected, r.Tested, r.Declared = report.Expected, report.Tested, report.Tested
	r.Missing, r.Added, r.Excluded = report.Missing, report.Added, report.Excluded
	// A declaration in progress does not establish live proof or independent approval.
	r.Diagnostics = append(ds, records.CheckIntake(files, frozen.Locations())...)
	if built {
		r.Planned, ds = finish.Review(files, name, p, frozen)
		r.Diagnostics = append(r.Diagnostics, ds...)
	}
	return r
}
