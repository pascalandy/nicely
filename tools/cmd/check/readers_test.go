package main

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadInputs(t *testing.T) {
	root := t.TempDir()
	tracked := map[string]bool{"a/own": true, "b/file name": true, "c/stat": true, "d/other": true}
	text := "# test log\nopen own\ngetenv HOME\nopen ../b/file name\nchdir ../c\nstat stat\nopen untracked\nopen " + filepath.Join(root, "d/other") + "\n"
	got, err := readInputs(strings.NewReader(text), root, "a", tracked)
	if err != nil || !maps.Equal(got, map[string]bool{"b/file name": true, "c/stat": true, "d/other": true}) {
		t.Fatal(got, err)
	}
	for _, s := range []string{"", "bad\nopen own", "# test log\nopen", "# test log\nstat ", "# test log\nother name"} {
		if _, err := readInputs(strings.NewReader(s), root, "a", tracked); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestVerifyReaders(t *testing.T) {
	readers := map[string][]string{"full": {"one"}, "first": {"one", "two"}, "second": {"two"}}
	choose := func(c changes, full bool) (plan, error) {
		if full || len(c.Paths) != 1 {
			t.Fatal(c, full)
		}
		if c.Paths[0] == "full" {
			return plan{Tier: "full"}, nil
		}
		return plan{Tier: "affected", Targets: []target{{Dir: "two"}}}, nil
	}
	if err := verifyReaders(readers, choose); err == nil || err.Error() != "first skips reader one" {
		t.Fatal(err)
	}
	readers["first"] = []string{"two"}
	if err := verifyReaders(readers, choose); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("discovery")
	if err := verifyReaders(readers, func(changes, bool) (plan, error) { return plan{}, failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

func TestAuditReaders(t *testing.T) {
	root := fixture(t)
	logs := t.TempDir()
	if err := auditReaders(t.Context(), root, logs); err == nil {
		t.Fatal("accepted missing logs")
	}
	put(t, logs, "tools/cmd/read/test.log", "# test log\nopen ../../../providers/qpdf/warnings.go\n")
	if err := auditReaders(t.Context(), root, logs); err == nil || !strings.Contains(err.Error(), "skips reader tools/cmd/read") {
		t.Fatal(err)
	}
	put(t, logs, "tools/cmd/read/test.log", "# test log\nopen ../../../go.mod\n")
	if err := auditReaders(t.Context(), root, logs); err != nil {
		t.Fatal(err)
	}
}

func TestExternalReaders(t *testing.T) {
	root := fixture(t)
	const finish = "tools/cmd/distill/finish"
	const migration = "tools/cmd/distill/migration"
	const docs = "tools/cmd/plan"
	for _, dir := range []string{finish, migration, docs, "tools/cmd/distill"} {
		put(t, root, dir+"/read_test.go", "package main\nimport \"testing\"\nfunc TestRead(t *testing.T){}\n")
	}
	put(t, root, "providers/qpdf/change_test.go", "package qpdf\n")
	put(t, root, "providers/qpdf/client/read_test.go", "package client\n")
	put(t, root, "sdk/i18n/catalog.go", "package i18n\n")
	choose := newPlanner(t.Context(), root)
	for name, want := range map[string][]string{
		"providers/qpdf/manifest.toml":      {"providers/qpdf/client"},
		"providers/qpdf/testdata/image.jpg": {"providers/qpdf/client"},
		"providers/qpdf/warnings.go":        {finish, docs},
		"providers/qpdf/change_test.go":     {migration, docs},
		"providers/qpdf/selection.toml":     {finish},
		"providers/qpdf/progress.toml":      {docs},
		"tools/cmd/distill/read_test.go":    {docs},
		"docs/reference/providers.md":       {"providers/skill"},
	} {
		p, err := choose(changes{Paths: []string{name}}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range want {
			if p.Tier != "affected" || !hasTarget(p, dir) {
				t.Errorf("%s missed %s: %+v", name, dir, p)
			}
		}
	}
}
