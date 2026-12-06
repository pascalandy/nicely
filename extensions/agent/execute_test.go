package agent

import (
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/extension"
	"github.com/pascalandy/nicely/sdk/i18n"
)

// TestLaunchSavesOnlyAWholeAnswer runs a Codex that exits 0, then reads its
// answer file in three ways. Codex invocation in spec.md says that the answer
// is the whole output file. A read that fails after some bytes, as an I/O
// error can, gives no answer to save, and the run stays unknown.
func TestLaunchSavesOnlyAWholeAnswer(t *testing.T) {
	codex, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	own, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	catalogs, err := i18n.Load(i18n.Locales(), own)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	t.Cleanup(func() { readFile = os.ReadFile })
	call := extension.Call{Printer: catalogs.Printer("en")}
	for _, c := range []struct {
		name, read string
		err        error
		want       string
	}{
		{"whole", "the answer", nil, ""},
		{"partial", "the ans", io.ErrUnexpectedEOF, "agent.run.publish_failed"},
		{"absent", "", fs.ErrNotExist, "agent.run.answer_missing"},
	} {
		readFile = func(string) ([]byte, error) { return []byte(c.read), c.err }
		text, _, problem, started := launch(context.Background(), call, task{codex: codex, timeout: time.Minute}, "r1")
		if c.want == "" {
			if string(text) != c.read || problem != nil || !started {
				t.Errorf("%s: launch gave %q, %+v, started %v; want the answer", c.name, text, problem, started)
			}
			continue
		}
		message := call.Printer.T(c.want, map[string]any{"ID": "r1"})
		if text != nil || problem == nil || problem.Code != contract.Runtime || problem.Message != message || !started {
			t.Errorf("%s: launch gave %q, %+v, started %v; want RUNTIME %q", c.name, text, problem, started, message)
		}
	}
}
