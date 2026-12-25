package jpegoptim

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// place copies fixtures into a new folder.
func place(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fake installs a jpegoptim that logs its arguments and then runs script.
// The script sees the input as $in and its size as $size.
func fake(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "args")
	head := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'jpegoptim v1.5.7'; exit 0; fi\n" +
		"echo \"$*\" >> '" + log + "'\nfor in in \"$@\"; do :; done\nsize=$(($(/usr/bin/wc -c < \"$in\")))\n"
	if err := os.WriteFile(filepath.Join(bin, "jpegoptim"), []byte(head+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return log
}

// answers accepts the input in the probe, then writes payload as the result.
func answers(t *testing.T, payload string) string {
	t.Helper()
	path, err := filepath.Abs(payload)
	if err != nil {
		t.Fatal(err)
	}
	return "row=\"x.jpg,96x64,24bit,N,$size,3537,10.27,optimized\"\n" +
		"case \"$*\" in *--noaction*) echo \"$row\"; exit 0;; esac\n" +
		"echo \"$row\" >&2\n/bin/cat '" + path + "'\n"
}

const accept = "case \"$*\" in *--noaction*) echo \"x.jpg,96x64,24bit,N,$size,3537,10.27,optimized\"; exit 0;; esac\n"

func call(t *testing.T, command string, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "jpegoptim " + command, Args: args, Flags: flags, JSON: true, Printer: printer(t)}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(map[string]any)
	return registry(t).Decide(out), data
}

var writers = map[string]map[string]string{
	"optimize": nil, "compress": {"quality": "50"}, "strip": nil, "convert": {"to": "baseline"},
}

func TestEveryCommandNeedsJpegoptim(t *testing.T) {
	dir := place(t, "photo.jpg")
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for command, flags := range writers {
		providertest.Refuses(t, Provider, call(t, command, flags, filepath.Join(dir, "photo.jpg"), filepath.Join(dir, "out.jpg")), want, dir)
	}
	if got, _ := run(t, call(t, "estimate", nil, filepath.Join(dir, "photo.jpg"))); got != want {
		t.Fatalf("estimate: got %+v", got)
	}
}

func TestRefusalsKeepEveryFile(t *testing.T) {
	dir := place(t, "photo.jpg", "truncated.jpg", "huge.jpg", "optimal.jpg")
	if err := os.WriteFile(filepath.Join(dir, "text.jpg"), []byte("not a jpeg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("photo.jpg", filepath.Join(dir, "alias.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("optimal.jpg", filepath.Join(dir, "other.jpg")); err != nil {
		t.Fatal(err)
	}
	fake(t, answers(t, "testdata/optimal.jpg"))
	for _, tc := range []struct {
		name, command string
		flags         map[string]string
		in, out       string
		code          contract.Code
	}{
		{"text", "optimize", nil, "text.jpg", "new.jpg", "JPEGOPTIM_INVALID_INPUT"},
		{"truncated", "strip", nil, "truncated.jpg", "new.jpg", "JPEGOPTIM_INVALID_INPUT"},
		{"too many pixels", "convert", nil, "huge.jpg", "new.jpg", "JPEGOPTIM_TOO_LARGE"},
		{"occupied", "optimize", nil, "photo.jpg", "optimal.jpg", contract.ConfirmationRequired},
		{"missing input", "optimize", nil, "missing.jpg", "new.jpg", contract.UsageInvalid},
		{"missing parent", "optimize", nil, "missing/../photo.jpg", "new.jpg", contract.UsageInvalid},
		{"missing output folder", "optimize", nil, "photo.jpg", "missing/new.jpg", contract.UsageInvalid},
		{"same file", "optimize", map[string]string{"force": "true"}, "photo.jpg", "photo.jpg", contract.UsageInvalid},
		{"alias of the input", "optimize", map[string]string{"force": "true"}, "photo.jpg", "alias.jpg", contract.UsageInvalid},
		{"output of another type", "optimize", nil, "photo.jpg", "new.png", contract.UsageInvalid},
		{"folder input", "optimize", nil, ".", "new.jpg", contract.UsageInvalid},
		{"link output", "optimize", map[string]string{"force": "true"}, "photo.jpg", "other.jpg", contract.UsageInvalid},
		{"folder output", "optimize", map[string]string{"force": "true"}, "photo.jpg", ".", contract.UsageInvalid},
		{"negative threshold", "optimize", map[string]string{"threshold": "-1"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"negative quality", "compress", map[string]string{"quality": "-1"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"size of 0 percent", "compress", map[string]string{"size": "0%"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"size without a number", "compress", map[string]string{"size": "abc"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"size over the range", "compress", map[string]string{"size": "1000000"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"threshold over 100", "optimize", map[string]string{"threshold": "101"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"quality over 100", "compress", map[string]string{"quality": "101"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"size of zero", "compress", map[string]string{"size": "0"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
		{"size of 100 percent", "compress", map[string]string{"size": "100%"}, "photo.jpg", "new.jpg", contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := call(t, tc.command, tc.flags, dir+"/"+tc.in, dir+"/"+tc.out)
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRejectsInput(t *testing.T) {
	dir := place(t, "photo.jpg")
	fake(t, "echo 'photo.jpg,96x64,24bit,N,,,,,,\"error: skipped due to decoding errors\"'\nexit 1\n")
	c := call(t, "optimize", nil, dir+"/photo.jpg", dir+"/new.jpg")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "JPEGOPTIM_INVALID_INPUT", Exit: contract.ExitUsage}, dir)
}

func TestHumanText(t *testing.T) {
	dir := place(t, "photo.jpg")
	fake(t, answers(t, "testdata/optimal.jpg"))
	for _, tc := range []struct{ command, dry, want string }{
		{"optimize", "true", "Would write \""}, {"optimize", "false", "Wrote \""}, {"estimate", "false", "with a lossless pass"},
	} {
		var text bytes.Buffer
		c := call(t, tc.command, map[string]string{"dry-run": tc.dry}, dir+"/photo.jpg", dir+"/new.jpg")
		c.JSON, c.Stdout = false, &text
		if got, _ := run(t, c); got.Exit != 0 || !strings.Contains(text.String(), tc.want) {
			t.Fatalf("%+v: got %+v, %q", tc, got, text.String())
		}
	}
}

func TestCancels(t *testing.T) {
	dir := place(t, "photo.jpg")
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, accept+": > '"+marker+"'\nexec /bin/sleep 10\n")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		c := call(t, "optimize", nil, dir+"/photo.jpg", dir+"/new.jpg")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return optimize(ctx, c) })
	}
}
