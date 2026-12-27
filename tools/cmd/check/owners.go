package main

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// shared reports whether a file reaches the SDK or the program that a rendered provider and the
// scripts run. The template test and the script tests prove both, and no Go test replaces them.
func shared(name string) bool {
	if strings.HasPrefix(name, "providers/skill/") {
		// The template test reads the nicely-providers skill. The program compiles the rest in.
		return strings.HasPrefix(name, "providers/skill/nicely-providers/") ||
			!strings.HasSuffix(name, "_test.go") && path.Ext(name) == ".go" && !strings.Contains(name, "/testdata/") ||
			name == "providers/skill/manifest.toml" || strings.HasPrefix(name, "providers/skill/locales/")
	}
	// Neither test compiles a file for the other system. go vet reads it instead.
	if systemName(path.Base(name)) != "" {
		return false
	}
	return !strings.HasSuffix(name, "_test.go") && !strings.Contains(name, "/testdata/") &&
		(strings.HasPrefix(name, "sdk/") || strings.HasPrefix(name, "internal/") || strings.HasPrefix(name, "cmd/ncly/"))
}

// scenarioFile names the package that reads a file outside its folder: the scenarios of core run in cmd/ncly.
// The files of the bundled skill have scenarios too, so both select every Go package.
func scenarioFile(name string) (string, bool) {
	switch ext := path.Ext(name); {
	case strings.HasPrefix(name, "testdata/script/"):
		return "cmd/ncly", ext == ".txtar" || ext == ".md"
	case strings.HasPrefix(name, "providers/skill/"):
		return "providers/skill", ext == ".md" || ext == ".toml" || ext == ".txtar"
	}
	return "", false
}

// embedded reports whether an SDK or core package compiles this file in. A deleted file has no owner left.
func embedded(all []pkg, root, name string) (pkg, bool) {
	if !strings.HasPrefix(name, "sdk/") && !strings.HasPrefix(name, "internal/") {
		return pkg{}, false
	}
	file := repositoryPath(root, name)
	for _, pkg := range all {
		for _, embed := range pkg.embeds {
			if filepath.Join(pkg.dir, filepath.FromSlash(embed)) == file {
				return pkg, true
			}
		}
	}
	return pkg{}, false
}

// systemName returns the system in the name of a Go file. It returns nothing for the current system,
// and for a system without a release.
func systemName(base string) string {
	goos := map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS]
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".go"), "_test")
	if goos == "" || !strings.HasSuffix(stem, "_"+goos) {
		return ""
	}
	return goos
}

// otherSystem names the system of a Go file that this one ignores, when Go compiles the file there.
func otherSystem(ctx context.Context, root string, owner pkg, base string) (string, error) {
	goos := systemName(base)
	if goos == "" || owner.module != "." || !slices.Contains(owner.ignored, base) {
		return "", nil
	}
	cmd := child(ctx, root, []string{"GOOS=" + goos, "CGO_ENABLED=0"}, "go", "list", "-f",
		"{{range .GoFiles}}{{.}}\n{{end}}{{range .TestGoFiles}}{{.}}\n{{end}}{{range .XTestGoFiles}}{{.}}\n{{end}}", owner.name)
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go discovery for %s: %w", goos, err)
	}
	if !slices.Contains(strings.Split(string(data), "\n"), base) {
		return "", nil
	}
	return goos, nil
}

// raceTests returns the packages whose only run in the full tier is under the race detector.
// scripts/test.sh owns that list. A name of no known package fails, because it would drop the detector.
func raceTests(ctx context.Context, root string, all []pkg) (map[string]bool, error) {
	data, err := output(ctx, root, "bash", filepath.Join(root, "scripts/test.sh"), "packages", "race")
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, name := range strings.Fields(string(data)) {
		if !slices.ContainsFunc(all, func(pkg pkg) bool { return pkg.name == name }) {
			return nil, fmt.Errorf("scripts/test.sh names an unknown package for the race detector: %q", name)
		}
		names[name] = true
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("scripts/test.sh names no package for the race detector")
	}
	return names, nil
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

// documentOwners names the packages whose tests read a document. Every document also belongs to the tools tests.
func documentOwners(name string) ([]string, bool) {
	if filepath.Ext(name) == ".md" {
		// The tests of providers/skill read the skills of the maintainers, and run the searches of the
		// provider review. A script of these skills has other readers, so it selects full checks.
		if strings.HasPrefix(name, ".agents/skills/") || name == "docs/reference/providers.md" {
			return []string{"providers/skill"}, true
		}
		if strings.HasPrefix(name, "docs/reference/contract/") {
			return []string{"internal/cli", "sdk/contract", "providers/skill"}, true
		}
		if name == "docs/reference/architecture.md" || name == "docs/reference/core-spec.md" {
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
	// Only the tools tests read a plan graph or the record of a UAT.
	return nil, filepath.Ext(name) == ".json" && (strings.HasPrefix(name, "plan/") || strings.HasPrefix(name, "docs/qa/"))
}
