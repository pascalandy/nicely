package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func makePlan(ctx context.Context, root string, c changes, full bool) (plan, error) {
	if err := checkModules(ctx, root); err != nil {
		return plan{}, err
	}
	return newPlanner(ctx, root)(c, full)
}

func selectPlan(ctx context.Context, root string, c changes, full bool, load func() ([]pkg, error), race func() (map[string]bool, error)) (plan, error) {
	p := plan{Tier: "affected", Base: c.Base, Head: c.Head, Paths: c.Paths, Targets: []target{}}
	fallback := func(reason string) (plan, error) {
		p.Tier, p.Reasons, p.Targets = "full", []string{reason}, []target{}
		p.Integration = true
		p.Shared, p.Foreign = false, nil
		return p, nil
	}
	if full {
		return fallback("explicit full tier")
	}
	docs, distill, broad := false, false, false
	extraReaders := map[string]bool{}
	assertions, providers := map[string]bool{}, map[string]bool{}
	var compiled []string
	foreign := ""
	for _, name := range c.Paths {
		p.Shared = p.Shared || shared(name)
		parts := strings.Split(name, "/")
		if filepath.Ext(name) == ".go" && (parts[0] == "providers" || parts[0] == "tools") {
			extraReaders["tools/cmd/plan"] = true
			if parts[0] == "providers" {
				extraReaders["tools/cmd/distill/finish"] = true
				if strings.HasSuffix(name, "_test.go") {
					extraReaders["tools/cmd/distill/migration"] = true
				}
			}
		}
		if len(parts) == 3 && parts[0] == "providers" {
			switch parts[2] {
			case "progress.toml", "inventory.toml", "selection.toml", "selection.sha256":
				distill = true
				extraReaders["tools/cmd/plan"] = true
				if parts[2] == "selection.toml" {
					extraReaders["tools/cmd/distill/finish"] = true
				}
				continue
			}
		}
		if owners, known := documentOwners(name); known {
			docs = true
			for _, dir := range owners {
				assertions[dir] = true
			}
			continue
		}
		// The files that a provider reads, and the files that register it, have known test owners.
		// The catalog rules read every provider, and the tools tests read its manifest, plan, links and records.
		if owner, static := providerFile(parts); static {
			providers[owner], assertions["sdk/i18n"] = true, true
			docs, distill = true, true
			continue
		}
		if owner, known := scenarioFile(name); known {
			providers[owner] = true
			docs, broad = true, true
			continue
		}
		domainPage := len(parts) == 4 && strings.HasPrefix(name, "skills/use-nicely/references/") && filepath.Ext(name) == ".md"
		if name == "docs/tool-graph/graph.toml" || name == "skills/use-nicely/SKILL.md" || domainPage {
			docs, distill = true, true
			continue
		}
		if filepath.Ext(name) != ".go" {
			if strings.HasPrefix(name, "sdk/") || strings.HasPrefix(name, "internal/") {
				compiled = append(compiled, name)
				continue
			}
			return fallback(fmt.Sprintf("external input or configuration: %q", name))
		}
		// The coverage test in tools/cmd/plan reads the guard files of every provider.
		docs = docs || parts[0] == "providers" && strings.HasSuffix(name, "_guard_test.go")
		if parts[0] == "providers" && !strings.HasSuffix(name, "_test.go") {
			distill = true
		}
		if strings.HasPrefix(name, "tools/cmd/check/") {
			return fallback(fmt.Sprintf("checker input: %q", name))
		}
	}
	if len(c.Paths) == 0 {
		p.Reasons = []string{"no changed packages; security and limits still execute"}
		return p, nil
	}
	all, err := load()
	if err != nil {
		return p, err
	}
	selected := map[string]bool{}
	byDir := map[string]pkg{}
	directories := map[string]string{}
	for _, pkg := range all {
		rel, err := filepath.Rel(root, pkg.dir)
		if err != nil {
			return p, err
		}
		rel = filepath.ToSlash(rel)
		byDir[rel], directories[pkg.dir] = pkg, rel
	}
	require := func(dir string) bool {
		pkg, ok := byDir[dir]
		if ok {
			selected[pkg.name] = true
		}
		return ok
	}
	for _, name := range compiled {
		owner, ok := embedded(all, root, name)
		if !ok {
			return fallback(fmt.Sprintf("external input or configuration: %q", name))
		}
		selected[owner.name] = true
	}
	// A provider with scenarios then selects every Go package below, as its Go files do.
	for dir := range providers {
		if !require(dir) {
			return fallback("provider files without a Go package: " + dir)
		}
		for sub := range byDir {
			if strings.HasPrefix(sub, dir+"/") {
				extraReaders[sub] = true
			}
		}
	}
	for _, name := range c.Paths {
		if filepath.Ext(name) != ".go" {
			continue
		}
		dir, found := filepath.Dir(repositoryPath(root, name)), false
		for _, pkg := range all {
			if pkg.dir != dir {
				continue
			}
			// Deleted files retain directory ownership. Ignored or unsupported Go inputs select full.
			_, statErr := os.Lstat(repositoryPath(root, name))
			if statErr != nil && !os.IsNotExist(statErr) {
				return p, statErr
			}
			if os.IsNotExist(statErr) {
				docs = true
				if goos := systemName(filepath.Base(name)); pkg.module == "." && goos != "" {
					foreign = goos
				}
			}
			if !slices.Contains(pkg.files, filepath.Base(name)) && !os.IsNotExist(statErr) {
				goos, err := otherSystem(ctx, root, pkg, filepath.Base(name))
				if err != nil {
					return p, err
				}
				if goos != "" {
					foreign, selected[pkg.name], found = goos, true, true
					continue
				}
				return fallback(fmt.Sprintf("Go input absent from active metadata: %q", name))
			}
			selected[pkg.name], found = true, true
			if strings.HasPrefix(pkg.module, "testdata/providers/standalone") {
				if !require(pkg.module) || !require("sdk/providertest") {
					return fallback("missing standalone dynamic test owner")
				}
			}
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
	if foreign != "" {
		names := []string{}
		for _, pkg := range all {
			if pkg.module == "." && selected[pkg.name] {
				names = append(names, pkg.name)
			}
		}
		slices.Sort(names)
		p.Foreign = map[string][]string{foreign: names}
	}
	raced := map[string]bool{}
	if len(selected) > 0 {
		names, err := race()
		if err != nil {
			return p, err
		}
		for name := range selected {
			raced[name] = names[name]
		}
	}
	for _, pkg := range all {
		if !selected[pkg.name] {
			continue
		}
		rel := directories[pkg.dir]
		if strings.HasPrefix(rel, "cmd/") || strings.HasPrefix(rel, "sdk/") || strings.HasPrefix(rel, "internal/") {
			broad = true
		}
		// Scenario folders are discovered dynamically by cmd/ncly, outside the import graph.
		parts := strings.Split(rel, "/")
		if len(parts) >= 2 && parts[0] == "providers" {
			scenario := repositoryPath(root, strings.Join(parts[:2], "/")+"/testdata/script")
			if _, err := os.Stat(scenario); err == nil {
				broad = true
			} else if !os.IsNotExist(err) {
				return p, err
			}
		}
	}
	p.Reasons = []string{"changed packages and reverse production, test, and external-test imports"}
	if broad {
		for _, dir := range []string{"cmd/ncly", "sdk/providertest", "testdata/providers/standalone", "testdata/providers/standalone-named"} {
			if !require(dir) {
				return fallback("missing broad Go test owner: " + dir)
			}
		}
		for _, pkg := range all {
			selected[pkg.name] = true
		}
		p.Reasons = append(p.Reasons, "shared Go or provider scenarios select every covered Go package")
	}
	merged := map[string]target{}
	add := func(pkg pkg, testsOnly, fresh bool) {
		rel := directories[pkg.dir]
		fresh = fresh || pkg.module != "." || rel == "cmd/ncly" || rel == "sdk/providertest"
		// Live provider tests execute installed programs whose bytes Go cannot cache.
		if strings.HasPrefix(rel, "providers/") && os.Getenv("NCLY_TEST_TARGET") != "" {
			fresh = true
		}
		key := pkg.module + "\x00" + pkg.name
		if previous, ok := merged[key]; ok {
			fresh = fresh || previous.Fresh
			testsOnly = testsOnly && previous.TestsOnly
		}
		merged[key] = target{Module: pkg.module, Package: pkg.name, Dir: rel, Fresh: fresh, TestsOnly: testsOnly, Race: raced[pkg.name]}
		// Only the proven qpdf leaf graph skips the conservative integration prerequisites.
		offline := testsOnly && extraReaders[rel] && pkg.module == "tools"
		p.Integration = p.Integration || !offline && rel != "providers/qpdf" && rel != "providers/qpdf/cmd/ncly-qpdf"
	}
	for _, pkg := range all {
		if selected[pkg.name] {
			add(pkg, false, false)
		}
	}
	if distill {
		owner, ok := byDir["tools/cmd/distill"]
		if !ok || owner.module != "tools" {
			return fallback("missing distillation test owner: tools/cmd/distill")
		}
		add(owner, true, true)
		p.Reasons = append(p.Reasons, "provider records require uncached distillation tests")
	}
	for dir := range extraReaders {
		if owner, ok := byDir[dir]; ok && slices.ContainsFunc(owner.files, func(name string) bool { return strings.HasSuffix(name, "_test.go") }) {
			add(owner, true, true)
		}
	}
	if docs || broad {
		for _, dir := range []string{"tools/cmd/plan", "tools/cmd/toolgraph"} {
			if owner, ok := byDir[dir]; !ok || owner.module != "tools" {
				return fallback("missing tools documentation test owner: " + dir)
			}
		}
		for _, pkg := range all {
			if pkg.module == "tools" {
				add(pkg, true, true)
			}
		}
	}
	for dir := range assertions {
		pkg, ok := byDir[dir]
		if !ok || pkg.module != "." {
			return fallback("missing documentation assertion owner: " + dir)
		}
		add(pkg, true, true)
	}
	if p.Shared {
		p.Reasons = append(p.Reasons, "shared code changed, so the whole check also runs the script tests and the template test")
	}
	if docs {
		p.Reasons = append(p.Reasons, "documentation readers unioned with Go impact; assertions run uncached")
	}
	for _, target := range merged {
		p.Targets = append(p.Targets, target)
	}
	slices.SortFunc(p.Targets, func(a, b target) int {
		return strings.Compare(a.Module+"\x00"+a.Package, b.Module+"\x00"+b.Package)
	})
	return p, nil
}
