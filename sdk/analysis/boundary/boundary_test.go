package boundary

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestBoundary(t *testing.T) {
	analysistest.Run(t, filepath.Join("..", "..", ".."), Analyzer, "./sdk/analysis/boundary/testdata/cases")
}
