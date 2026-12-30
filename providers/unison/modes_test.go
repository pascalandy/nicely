package unison

import (
	"bytes"
	"errors"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestStdoutModes(t *testing.T) {
	c := setup(t)
	c.Flags["force"] = "true"
	fake(t, "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: note (conflict)\\n' >&2; exit 1")

	for _, dry := range []string{"true", "false"} {
		t.Run("json-dry-"+dry, func(t *testing.T) {
			var buf bytes.Buffer
			call := c
			call.Flags = map[string]string{"force": "true", "dry-run": dry}
			call.JSON = true
			call.Stdout = &buf
			if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if buf.Len() != 0 {
				t.Fatalf("expected 0 stdout bytes in JSON mode, got %q", buf.String())
			}
		})
		t.Run("human-dry-"+dry, func(t *testing.T) {
			var buf bytes.Buffer
			call := c
			call.Flags = map[string]string{"force": "true", "dry-run": dry}
			call.JSON = false
			call.Stdout = &buf
			if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if buf.Len() == 0 || bytes.HasPrefix(bytes.TrimSpace(buf.Bytes()), []byte("{")) {
				t.Fatalf("expected localized non-JSON text, got %q", buf.String())
			}
			if dry == "false" && !bytes.Contains(buf.Bytes(), []byte(`Skipped "note (conflict)"`)) {
				t.Fatalf("expected skipped item line, got %q", buf.String())
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestConfirmation(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")

	t.Run("non-interactive", func(t *testing.T) {
		mustVerdict(t, dispatch(t.Context(), c), contract.ConfirmationRequired, 2)
	})
	t.Run("interactive-yes", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = bytes.NewBufferString("y\n")
		call.Stdout = &out
		if res := dispatch(t.Context(), call); len(res.Errors) != 0 {
			t.Fatal(res)
		}
	})
	t.Run("interactive-no", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = bytes.NewBufferString("n\n")
		call.Stdout = &out
		mustVerdict(t, dispatch(t.Context(), call), contract.ConfirmationRequired, 2)
	})
	t.Run("interactive-error", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = failingReader{}
		call.Stdout = &out
		mustVerdict(t, dispatch(t.Context(), call), contract.Runtime, 1)
	})
}
