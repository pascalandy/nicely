package wrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestExecAndStreamFile(t *testing.T) {
	writeFakeTool(t, `if [ "${1:-}" = "--version" ]; then echo "tool 1.5"; exit 0; fi
printf "streamed-body"`)
	stage := filepath.Join(t.TempDir(), "stage.out")
	ended, problem, err := StreamFile(t.Context(), provider.Call{Path: "demo run"}, Program{
		Name: "tool", Manifest: []byte(testManifest),
	}, stage)
	if err != nil || problem != nil || ended.Exit != 0 {
		t.Fatalf("StreamFile got ended=%+v problem=%+v err=%v", ended, problem, err)
	}
	got, readErr := os.ReadFile(stage)
	if readErr != nil || string(got) != "streamed-body" {
		t.Fatalf("stage file = %q (%v)", string(got), readErr)
	}
}
