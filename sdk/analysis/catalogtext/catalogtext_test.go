package catalogtext

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// root is the module of the SDK so test cases use real SDK and Cobra types.
var root = filepath.Join("..", "..", "..")

// TestCatalogText checks cross-package error field taint, display sinks,
// i18n.OutsideError misuse, and look-alikes that must pass.
func TestCatalogText(t *testing.T) {
	analysistest.Run(t, root, Analyzer,
		"./sdk/analysis/catalogtext/testdata/cases/client",
		"./sdk/analysis/catalogtext/testdata/cases/provider",
		"./sdk/analysis/catalogtext/testdata/cases/display",
	)
}

// TestCatalogTextSkipsDependenciesInAnyModuleCache checks that the text of a
// dependency, such as Cobra's help, stays out of the rule when GOMODCACHE lies
// outside a pkg/mod folder.
func TestCatalogTextSkipsDependenciesInAnyModuleCache(t *testing.T) {
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "modules")
	if err := os.Symlink(strings.TrimSpace(string(out)), moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMODCACHE", moved)
	analysistest.Run(t, root, Analyzer, "./sdk/analysis/catalogtext/testdata/cases/provider")
}
