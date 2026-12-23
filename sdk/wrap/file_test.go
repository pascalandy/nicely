package wrap

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestPendingWriteAndDisplay(t *testing.T) {
	link := PendingWrite(nil, false)
	if len(link) != 1 || link[0].ID != "publication.link" || link[0].Message == "" {
		t.Fatalf("unexpected link pending check: %+v", link)
	}
	rename := PendingWrite(nil, true)
	if len(rename) != 1 || rename[0].ID != "publication.rename" || rename[0].Message == "" {
		t.Fatalf("unexpected rename pending check: %+v", rename)
	}
	if got := Display("a\nb"); got != `"a\nb"` {
		t.Fatalf("Display = %q, want quoted graphic", got)
	}
}

func TestConfirmOverwrite(t *testing.T) {
	t.Run("non-interactive requires confirmation", func(t *testing.T) {
		ok, out := ConfirmOverwrite(t.Context(), provider.Call{Mode: contract.NonInteractive}, "/tmp/out.bin")
		if ok || len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
			t.Fatalf("got ok=%v out=%+v", ok, out)
		}
	})

	t.Run("interactive yes confirms", func(t *testing.T) {
		var out bytes.Buffer
		ok, res := ConfirmOverwrite(t.Context(), provider.Call{
			Mode: contract.Interactive, Stdin: strings.NewReader("y\n"), Stdout: &out,
		}, "/tmp/out.bin")
		if !ok || len(res.Errors) != 0 {
			t.Fatalf("got ok=%v res=%+v", ok, res)
		}
	})

	t.Run("interactive no declines", func(t *testing.T) {
		var out bytes.Buffer
		ok, res := ConfirmOverwrite(t.Context(), provider.Call{
			Mode: contract.Interactive, Stdin: strings.NewReader("n\n"), Stdout: &out,
		}, "/tmp/out.bin")
		if ok || len(res.Errors) != 1 || res.Errors[0].Code != contract.ConfirmationRequired {
			t.Fatalf("got ok=%v res=%+v", ok, res)
		}
	})
}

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
