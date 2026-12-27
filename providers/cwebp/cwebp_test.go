package cwebp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
			return handle(ctx, call(t, "encode", nil, in, filepath.Join(dir, "out.webp")))
		})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	out := filepath.Join(dir, "out.webp")
	old := writeFile(t, filepath.Join(dir, "old.webp"), "kept")
	raw, _ := os.ReadFile(in)
	cut := writeFile(t, filepath.Join(dir, "cut.png"), string(raw[:len(raw)-4]))
	for _, tc := range []struct {
		name, input, output string
		flags               map[string]string
		code                contract.Code
	}{
		{"no tool", in, out, nil, contract.PrereqMissing},
		{"alias", in, in, nil, contract.UsageInvalid},
		{"occupied", in, old, nil, contract.ConfirmationRequired},
		{"quality", in, out, map[string]string{"quality": "101"}, contract.UsageInvalid},
		{"crop", in, out, map[string]string{"crop": "1,0,0,2"}, contract.UsageInvalid},
		{"truncated", cut, out, nil, "CWEBP_INVALID_MEDIA"},
		{"parent", in, dir + "/none/../a", nil, contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools(t, "", "")
			exit := contract.ExitUsage
			if tc.code == contract.PrereqMissing {
				exit = contract.ExitHuman
			}
			providertest.Refuses(t, Provider, call(t, "encode", tc.flags, tc.input, tc.output), contract.Verdict{Lead: tc.code, Exit: exit}, dir)
		})
	}
}

func TestBrokenOutput(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	old := writeFile(t, filepath.Join(dir, "old.webp"), "kept")
	tools(t, "echo 'Dimension: 2 x 1' >&2\nprintf RIFF > \"$2\"\n", "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")
	mustRefuse(t, call(t, "encode", map[string]string{"force": "true"}, in, old), contract.Runtime, contract.ExitRuntime)
	if b, _ := os.ReadFile(old); string(b) != "kept" {
		t.Fatal("replaced output")
	}
}

func TestDumpPathsAndPublication(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	in := writeImage(t, "-input.png")
	const script = `echo 'Dimension: 2 x 1' >&2
case "$*" in
 *./-input.png) ;;
 *) exit 1 ;;
esac
if [ "$1" = -d ]; then printf 'P5\n2 2\n255\n1234' > "$2"; fi
`
	tools(t, script, "")
	mask := syscall.Umask(0o077)
	defer syscall.Umask(mask)
	for _, dry := range []string{"true", "false"} {
		c := call(t, "dump", map[string]string{"dry-run": dry}, in, "link/../planes.pgm")
		var buf strings.Builder
		c.JSON = false
		c.Stdout = &buf
		if v, _ := run(t, c); v.Exit != 0 || !strings.Contains(buf.String(), "planes.pgm") {
			t.Fatalf("%+v %s", v, buf.String())
		}
		if dry == "true" {
			if !strings.Contains(buf.String(), "Would dump") {
				t.Fatal(buf.String())
			}
			if _, err := os.Stat("real/planes.pgm"); !os.IsNotExist(err) {
				t.Fatal("dry run wrote output")
			}
		}
	}
	info, err := os.Stat("real/planes.pgm")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	tools(t, script+"echo competing > real/planes.pgm\n", "")
	mustRefuse(t, call(t, "dump", map[string]string{"force": "true"}, in, "real/planes.pgm"), "CWEBP_OUTPUT_CONFLICT", contract.ExitRuntime)
	if b, _ := os.ReadFile("real/planes.pgm"); string(b) != "competing\n" {
		t.Fatal("lost competing write")
	}
}

func TestUnknownFailure(t *testing.T) {
	in := writeImage(t, filepath.Join(t.TempDir(), "in.png"))
	tools(t, "echo unexpected >&2; exit 1\n", "")
	mustRefuse(t, call(t, "estimate", nil, in), contract.Runtime, contract.ExitRuntime)
}
