package catalogtext

import (
	"path/filepath"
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
