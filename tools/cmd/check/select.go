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
	Module    string `json:"module"`
	Package   string `json:"package"`
	Dir       string `json:"dir"`
	Fresh     bool   `json:"uncached"`
	TestsOnly bool   `json:"tests_only,omitempty"`
}

type plan struct {
	Tier        string   `json:"tier"`
	Base        string   `json:"base"`
	Head        string   `json:"head"`
	Paths       []string `json:"paths"`
	Reasons     []string `json:"reasons"`
	Targets     []target `json:"targets"`
	Integration bool     `json:"integration"`
}

func makePlan(ctx context.Context, root string, c changes, full bool) (plan, error) {
	p := plan{Tier: "affected", Base: c.Base, Head: c.Head, Paths: c.Paths, Targets: []target{}}
	if err := checkModules(ctx, root); err != nil {
		return p, err
	}
	fallback := func(reason string) (plan, error) {
		p.Tier, p.Reasons, p.Targets = "full", []string{reason}, []target{}
		p.Integration = true
		return p, nil
	}
	if full {
		return fallback("explicit full tier")
	}
	docs, distill := false, false
	assertions, providers := map[string]bool{}, map[string]bool{}
	for _, name := range c.Paths {
		parts := strings.Split(name, "/")
		if len(parts) == 3 && parts[0] == "providers" {
			switch parts[2] {
			case "progress.toml", "inventory.toml", "selection.toml", "selection.sha256":
				distill = true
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
		// The files that a provider reads, and the two files that register it, have known test owners.
		// The catalog rules read every provider, and the tools tests read its manifest, plan, links and records.
		if owner, static := providerFile(parts); static {
			providers[owner], assertions["sdk/i18n"] = true, true
			docs, distill = true, true
			continue
		}
		if name == "docs/tool-graph/graph.toml" || name == "skills/use-nicely/SKILL.md" {
			docs, distill = true, true
			continue
		}
		if filepath.Ext(name) != ".go" {
			return fallback(fmt.Sprintf("external input or configuration: %q", name))
		}
		if strings.HasPrefix(name, "tools/cmd/check/") {
			return fallback(fmt.Sprintf("checker input: %q", name))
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
	// A provider with scenarios then selects every Go package below, as its Go files do.
	for dir := range providers {
		if !require(dir) {
			return fallback("provider files without a Go package: " + dir)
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
			docs = docs || os.IsNotExist(statErr)
			if !slices.Contains(pkg.files, filepath.Base(name)) && !os.IsNotExist(statErr) {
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
	broad := false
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
		merged[key] = target{Module: pkg.module, Package: pkg.name, Dir: rel, Fresh: fresh, TestsOnly: testsOnly}
		// Only the proven qpdf leaf graph skips the conservative integration prerequisites.
		p.Integration = p.Integration || rel != "providers/qpdf" && rel != "providers/qpdf/cmd/ncly-qpdf"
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

// providerFile names the provider package that tests a file which the provider reads when it runs or is proven.
// Test data belongs to the package of its folder, as Go reads it.
func providerFile(parts []string) (string, bool) {
	if len(parts) < 3 || parts[0] != "providers" || parts[1] == "skill" {
		return "", false
	}
	// An attributes file changes how git reads other files, so no provider package answers for it.
	if parts[len(parts)-1] == ".gitattributes" {
		return "", false
	}
	if i := slices.Index(parts, "testdata"); i >= 2 && i < len(parts)-1 {
		return strings.Join(parts[:i], "/"), true
	}
	root := len(parts) == 3 && slices.Contains([]string{"manifest.toml", "intake.toml", "live.json"}, parts[2])
	folder := len(parts) > 3 && slices.Contains([]string{"locales", "skill", "sources"}, parts[2])
	return "providers/" + parts[1], root || folder
}

func documentOwners(name string) ([]string, bool) {
	if filepath.Ext(name) == ".md" {
		if strings.HasPrefix(name, "docs/north-star/contract/") {
			return []string{"internal/cli", "sdk/contract", "providers/skill"}, true
		}
		if name == "docs/north-star/architecture.md" || name == "docs/north-star/core-spec.md" {
			return []string{"internal/cli"}, true
		}
		if name == "README.md" || strings.HasPrefix(name, "docs/") || strings.HasPrefix(name, "plan/") {
			return nil, true
		}
		parts := strings.Split(name, "/")
		if parts[0] == "providers" && (len(parts) == 3 && parts[2] == "spec.md" || len(parts) == 4 && parts[2] == "spec") {
			return nil, true
		}
	}
	return nil, strings.HasPrefix(name, "plan/") && filepath.Ext(name) == ".json"
}
