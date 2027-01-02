package cwebp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
)

func TestCancelAfterDecoder(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, name := range []string{"replace", "create"} {
			t.Run(sig.String()+"/"+name, func(t *testing.T) {
				dir, dest, tmp := t.TempDir(), t.TempDir(), t.TempDir()
				t.Setenv("TMPDIR", tmp)
				in := writeImage(t, filepath.Join(dir, "in.png"))
				pixels, err := os.ReadFile(in)
				if err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(dest, "out.webp")
				replace := name == "replace"
				if replace {
					writeFile(t, out, "kept")
				}
				webp := writeFile(t, filepath.Join(dir, "valid.webp"), string(minimalWebP()))
				pipe := filepath.Join(dir, "decoded")
				if err := syscall.Mkfifo(pipe, 0o600); err != nil {
					t.Fatal(err)
				}
				tools(t, "echo 'Dimension: 2 x 1' >&2\n/bin/cp '"+webp+"' \"$3\"\n",
					"if [ \"$2\" = -o ]; then exec /bin/ln -s '"+pipe+"' \"$3\"; fi\necho 'can be decoded (dimensions: 2 x 1 )' >&2\n")
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(nil)
				// The reader opens the FIFO only after the final decoder has exited.
				done := make(chan error, 1)
				go func() {
					w, err := os.OpenFile(pipe, os.O_WRONLY, 0)
					if err == nil {
						cancel(runner.SignalCause{Signal: sig})
						_, err = w.Write(pixels)
						_ = w.Close()
					}
					done <- err
				}()
				c := call(t, "encode", map[string]string{"lossless": "true", "force": strconv.FormatBool(replace)}, in, out)
				outcome := handle(ctx, c)
				if ctx.Err() == nil {
					unblock, _ := os.OpenFile(pipe, os.O_RDWR, 0)
					if unblock != nil {
						defer func() { _ = unblock.Close() }()
					}
					t.Fatalf("decoder read not reached: %+v", outcome)
				}
				if writeErr := <-done; writeErr != nil {
					t.Fatal(writeErr)
				}
				if registry(t).Decide(outcome) != want || len(outcome.Errors) != 1 || outcome.Errors[0].Code != want.Lead || !strings.Contains(outcome.Errors[0].Message, filepath.Base(in)) {
					t.Errorf("want %v naming %s, got %+v", want, in, outcome)
				}
				data, readErr := os.ReadFile(out)
				if replace && (readErr != nil || string(data) != "kept") || !replace && !errors.Is(readErr, os.ErrNotExist) {
					t.Errorf("destination changed: %q, %v", data, readErr)
				}
				for _, d := range []string{tmp, dest} {
					entries, err := os.ReadDir(d)
					if err != nil {
						t.Fatal(err)
					}
					for _, entry := range entries {
						if !replace || d != dest || entry.Name() != "out.webp" {
							t.Errorf("unexpected residue %s", entry.Name())
						}
					}
				}
			})
		}
	}
}

func TestDeferredChecks(t *testing.T) {
	dir := t.TempDir()
	png := writeImage(t, filepath.Join(dir, "in.png"))
	jpg := writeImage(t, filepath.Join(dir, "in.jpg"))
	out := filepath.Join(dir, "out")
	tools(t, "exit 0", "exit 0")
	for _, tc := range []struct {
		verb, in string
		flags    map[string]string
		want     []string
	}{
		{"encode", png, map[string]string{}, []string{"webp.decode"}},
		{"encode", png, map[string]string{"lossless": "true"}, []string{"webp.decode", "png.pixels"}},
		{"encode", png, map[string]string{"lossless": "false"}, []string{"webp.decode"}},
		{"encode", jpg, map[string]string{"lossless": "true"}, []string{"webp.decode"}},
		{"encode", png, map[string]string{"lossless": "true", "resize": "1,1"}, []string{"webp.decode"}},
		{"dump", png, map[string]string{}, []string{"pgm.planes"}},
	} {
		tc.flags["dry-run"] = "true"
		v, data := run(t, call(t, tc.verb, tc.flags, tc.in, out))
		checks, _ := data["pending_checks"].([]provider.PendingCheck)
		var ids []string
		for _, c := range checks {
			ids = append(ids, c.ID)
		}
		if v.Exit != 0 || !slices.Equal(ids, append([]string{"publication.link"}, tc.want...)) {
			t.Errorf("%s %s %v: %v %+v", tc.verb, tc.in, tc.flags, ids, v)
		}
	}
}

func TestSignalDoesNotHideFailure(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(runner.SignalCause{Signal: syscall.SIGINT})
	c := call(t, "encode", nil, "in.png", "out.webp")
	got := failure(ctx, c, errors.New("decoder failed"))
	if got.Signal != contract.NoSignal || len(got.Errors) != 1 || got.Errors[0].Code != contract.Runtime {
		t.Fatalf("lost decoder failure: %+v", got)
	}
}
