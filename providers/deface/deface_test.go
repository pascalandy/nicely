package deface

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) provider.Call {
	t.Helper()
	b, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err = json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for name, data := range plan.Fixtures {
		if err = os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile("short-"+name, data[:len(data)-1], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "deface mask", Args: []string{"portrait.png", "out.png"}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true}
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "deface"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.5.0; exit 0; fi\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

const save = "while [ \"$1\" != --output ]; do shift; done; /bin/cat \"$4\" > \"$2\""

func TestRefusals(t *testing.T) {
	c := setup(t)
	fake(t, "exit 1")
	for _, tc := range []struct {
		src, dst string
		code     contract.Code
	}{
		{"bad.png", "out.png", "DEFACE_INPUT"},
		{"short-portrait.png", "out.png", "DEFACE_INPUT"},
		{"short-clip.mp4", "out.mp4", "DEFACE_INPUT"},
		{"missing/../portrait.png", "out.png", "DEFACE_INPUT"},
		{"portrait.png", "missing/../out.png", "DEFACE_OUTPUT"},
		{"portrait.png", "portrait.png", "DEFACE_OUTPUT"},
		{"portrait.png", "red.png", "DEFACE_EXISTS"},
	} {
		c.Args = []string{tc.src, tc.dst}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: 2}, ".")
	}
	c.Args = []string{"portrait.png", "out.png"}
	for _, flags := range []map[string]string{{"threshold": "NaN"}, {"threshold": "1.1"}, {"style": "image"}, {"keep-audio": "true"}, {"style": "solid", "boxes": "true"}} {
		c.Flags = flags
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DEFACE_INPUT", Exit: 2}, ".")
	}
	c.Flags = nil
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, ".")
}

func TestPublish(t *testing.T) {
	c := setup(t)
	fake(t, save)
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link"), os.Rename("portrait.png", "real/-in.png"), os.Symlink("real/-in.png", "-in.png")); err != nil {
		t.Fatal(err)
	}
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, pair := range [][]string{{"-in.png", "-out.png"}, {"link/../-in.png", "link/../out.png"}, {"clip.mp4", "out.mp4"}} {
		c.Args = pair
		c.Flags["keep-metadata"] = "true"
		if pair[0] == "clip.mp4" {
			c.Flags["keep-audio"] = "true"
			delete(c.Flags, "keep-metadata")
		}
		for _, dry := range []string{"true", "false"} {
			var stdout bytes.Buffer
			c.JSON = false
			c.Stdout = &stdout
			c.Flags["dry-run"] = dry
			got := mask(t.Context(), c)
			if len(got.Errors) != 0 || !strings.Contains(stdout.String(), pair[1]) {
				t.Fatalf("%+v %s", got, stdout.String())
			}
			info, err := os.Stat(pair[1])
			if dry == "true" {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatal("dry run wrote a file")
				}
			} else if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("%v %v", info, err)
			}
		}
	}
}

func TestFailure(t *testing.T) {
	for _, script := range []string{"exit 7", "exit 0", strings.Replace(save, "$4", "short-portrait.png", 1), "echo rival > out.png; " + save} {
		t.Run(script, func(t *testing.T) {
			c := setup(t)
			fake(t, script)
			c.Flags["keep-metadata"] = "true"
			want := contract.Runtime
			if strings.HasPrefix(script, "echo") {
				want = "DEFACE_EXISTS"
			}
			got := mask(t.Context(), c)
			if len(got.Errors) != 1 || got.Errors[0].Code != want {
				t.Fatalf("%+v", got)
			}
			b, err := os.ReadFile("out.png")
			if want == contract.Runtime && !errors.Is(err, fs.ErrNotExist) || want != contract.Runtime && string(b) != "rival\n" {
				t.Fatal("unsafe publication")
			}
			if dirs, _ := filepath.Glob(".ncly-*"); len(dirs) != 0 {
				t.Fatal(dirs)
			}
		})
	}
}

func TestCancels(t *testing.T) {
	c := setup(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{"portrait.png"}}, func(ctx context.Context) contract.Outcome { return mask(ctx, c) })
	}
}

func TestDamagedMedia(t *testing.T) {
	c := setup(t)
	fake(t, save)
	for name, tag := range map[string]string{"clip.mp4": "mdat", "portrait.png": "IDAT"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		index := bytes.Index(raw, []byte(tag))
		if index < 4 {
			t.Fatal(tag)
		}
		inconsistent := bytes.Clone(raw)
		inconsistent[index-1]++
		c.Args = []string{name, "out" + filepath.Ext(name)}
		for _, bad := range [][]byte{inconsistent, raw[:index+10], append(bytes.Clone(raw), 0)} {
			if err := os.WriteFile(name, bad, 0o600); err != nil {
				t.Fatal(err)
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "DEFACE_INPUT", Exit: 2}, ".")
		}
	}
}

func TestTruncatedVideo(t *testing.T) {
	c := setup(t)
	c.Args = []string{"clip.mp4", "out.mp4"}
	c.Flags["keep-audio"] = "true"
	fake(t, strings.Replace(save, "$4", "short-clip.mp4", 1))
	out := mask(t.Context(), c)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatal(out)
	}
	if _, err := os.Stat("out.mp4"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("published truncated video")
	}
}
