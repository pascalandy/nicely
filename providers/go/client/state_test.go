package client

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDisposableCache(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOFLAGS", "-mod=vendor")
	env := environment(root)
	if env["GOMODCACHE"] != filepath.Join(root, "GOMODCACHE") || !strings.Contains(env["GOFLAGS"], "-modcacherw") || strings.Contains(env["GOFLAGS"], "-mod=vendor") {
		t.Fatal("module cache must stay private and removable")
	}
}

func TestChangedEnvironment(t *testing.T) {
	for _, text := range []string{"{}", `{"CGO_ENABLED":"0"}`, `{"GOOS":"linux","GOARCH":"amd64"}`} {
		if !validReport(Operations["go env-changed"].Words, text) {
			t.Errorf("rejected %s", text)
		}
	}
}

func TestCoverage(t *testing.T) {
	p := Plan{Operation: Operations["go test-coverage"]}
	if value, ok := p.Coverage("ok example.org/app coverage: 78.5% of statements"); !ok || value != 78.5 {
		t.Errorf("got %v, %v", value, ok)
	}
	for _, text := range []string{"", "coverage: [no statements]", "coverage: 101% of statements", "coverage: NaN% of statements"} {
		if _, ok := p.Coverage(text); ok {
			t.Errorf("accepted %q", text)
		}
	}
}
