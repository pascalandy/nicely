package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type target struct {
	Module  string `json:"module"`
	Package string `json:"package"`
	Dir     string `json:"dir"`
	Fresh   bool   `json:"uncached"`
}

type plan struct {
	Tier    string   `json:"tier"`
	Base    string   `json:"base"`
	Head    string   `json:"head"`
	Paths   []string `json:"paths"`
	Reasons []string `json:"reasons"`
	Targets []target `json:"targets"`
}

func makePlan(ctx context.Context, root string, c changes, full bool) (plan, error) {
	p := plan{Tier: "affected", Base: c.Base, Head: c.Head, Paths: c.Paths, Targets: []target{}}
	if err := checkModules(ctx, root); err != nil {
		return p, err
	}
	fallback := func(reason string) (plan, error) {
		p.Tier, p.Reasons, p.Targets = "full", []string{reason}, []target{}
		return p, nil
	}
	if full {
		return fallback("explicit full tier")
	}
	for _, name := range c.Paths {
		if filepath.Ext(name) != ".go" {
			return fallback(fmt.Sprintf("external input or configuration: %q", name))
		}
		if strings.HasPrefix(name, "tools/cmd/check/") || strings.HasPrefix(name, "sdk/") || strings.HasPrefix(name, "internal/") || strings.HasPrefix(name, "cmd/") {
			return fallback(fmt.Sprintf("shared runtime or checker input: %q", name))
		}
	}
	if len(c.Paths) == 0 {
		p.Reasons = []string{"no changed packages; security and limits still execute"}
		return p, nil
	}
	start := time.Now()
	all, err := packages(ctx, root)
	timing("metadata", start, err)
	if err != nil {
		return p, err
	}
	selected := map[string]bool{}
	for _, name := range c.Paths {
		dir, found := filepath.Dir(repositoryPath(root, name)), false
		for _, pkg := range all {
			if pkg.dir != dir {
				continue
			}
			// Deleted files retain directory ownership. Ignored or unsupported Go inputs select full.
			_, statErr := os.Lstat(repositoryPath(root, name))
			if !slices.Contains(pkg.files, filepath.Base(name)) && !os.IsNotExist(statErr) {
				return fallback(fmt.Sprintf("Go input absent from active metadata: %q", name))
			}
			selected[pkg.name], found = true, true
		}
		if !found {
			return fallback(fmt.Sprintf("unknown package ownership: %q", name))
		}
	}
	for changed := true; changed; {
		changed = false
		for _, pkg := range all {
			if selected[pkg.name] {
				continue
			}
			for _, dependency := range pkg.imports {
				if selected[dependency] {
					selected[pkg.name], changed = true, true
					break
				}
			}
		}
	}
	for _, pkg := range all {
		if !selected[pkg.name] {
			continue
		}
		rel, err := filepath.Rel(root, pkg.dir)
		if err != nil {
			return p, err
		}
		rel = filepath.ToSlash(rel)
		if rel == "cmd/ncly" || strings.HasPrefix(rel, "sdk/") || strings.HasPrefix(rel, "internal/") {
			return fallback("selected shared binary or external reader: " + rel)
		}
		// Scenario folders are discovered dynamically by cmd/ncly, outside the import graph.
		parts := strings.Split(rel, "/")
		if len(parts) >= 2 && parts[0] == "providers" {
			scenario := repositoryPath(root, strings.Join(parts[:2], "/")+"/testdata/script")
			if _, err := os.Stat(scenario); err == nil {
				return fallback("provider scenarios require the shared host: " + parts[1])
			} else if !os.IsNotExist(err) {
				return p, err
			}
		}
		fresh := pkg.module != "."
		// Live qpdf tests execute the installed ncly and qpdf binaries, whose bytes Go cannot cache.
		if rel == "providers/qpdf" && os.Getenv("NCLY_TEST_TARGET") != "" {
			fresh = true
		}
		p.Targets = append(p.Targets, target{Module: pkg.module, Package: pkg.name, Dir: rel, Fresh: fresh})
	}
	slices.SortFunc(p.Targets, func(a, b target) int {
		return strings.Compare(a.Module+"\x00"+a.Package, b.Module+"\x00"+b.Package)
	})
	p.Reasons = []string{"changed packages and reverse production, test, and external-test imports"}
	return p, nil
}
