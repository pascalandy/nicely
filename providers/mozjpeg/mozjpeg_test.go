package mozjpeg

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := writeImage(t, filepath.Join(dir, "in.png")), filepath.Join(dir, "started")
	tools(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", "exit 0")
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return handle(ctx, call(t, "encode", nil, in, filepath.Join(dir, "out.jpg")))
		})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	out := filepath.Join(dir, "out.jpg")
	for _, tc := range []struct {
		name, script, quality string
		code                  contract.Code
		exit                  contract.ExitCode
	}{
		{"missing", "", "", contract.PrereqMissing, 78},
		{"quality", "exit 0", "101", contract.UsageInvalid, 2},
		{"bad", "echo \"MozJPEG can't read the image\" >&2;exit 1", "", "MOZJPEG_INVALID_MEDIA", 2},
		{"unknown", "exit 1", "", contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools(t, tc.script, "")
			flags := map[string]string{}
			if tc.quality != "" {
				flags["quality"] = tc.quality
			}
			providertest.Refuses(t, Provider, call(t, "encode", flags, in, out), contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
		})
	}
	tools(t, "exit 0", "")
	providertest.Refuses(t, Provider, call(t, "optimize", nil, in, out), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	providertest.Refuses(t, Provider, call(t, "encode", nil, in, in), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
}

func TestConflict(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.jpg"))
	out := writeFile(t, filepath.Join(dir, "out.jpg"), "before")
	tools(t, "", "echo changed > '"+out+"'\n/bin/cp \"$5\" \"$4\"")
	v, _ := run(t, call(t, "grayscale", map[string]string{"force": "true"}, in, out))
	if v.Lead != "MOZJPEG_OUTPUT_CONFLICT" || v.Exit != 1 {
		t.Fatal(v)
	}
}

func TestTruncatedOutput(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.jpg"))
	out := writeFile(t, filepath.Join(dir, "out.jpg"), "before")
	tools(t, "", "printf '\\377\\330' > \"$4\"")
	v, _ := run(t, call(t, "grayscale", map[string]string{"force": "true"}, in, out))
	if v.Lead != contract.Runtime || v.Exit != 1 {
		t.Fatal(v)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "before" {
		t.Fatal("changed destination")
	}
}
