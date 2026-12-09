package sharedstream_test

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/analysis/sharedstream"
	"golang.org/x/tools/go/analysis/analysistest"
)

// TestSharedStreams loads the cases in the module of the SDK, so they use the
// real runner.Program. history.go repeats the code that #564 reported, and
// fails first on b01764a0.
func TestSharedStreams(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "..", "..", "..", "..")
	analysistest.Run(t, root, sharedstream.Analyzer, "./sdk/analysis/sharedstream/testdata/cases")
}
