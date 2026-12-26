package monolith

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/monolith/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestSave(t *testing.T) {
	tool(t, `[ -d "$TMPDIR" ] && : > "$TMPDIR/monolith-left"`)
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	input := writeFile(t, filepath.Join(t.TempDir(), "page.html"), "<p>a</p>")
	all := flags{"no-audio": "true", "no-css": "true", "no-frames": "true", "no-fonts": "true", "no-images": "true", "no-js": "true", "no-video": "true"}
	for name, tc := range map[string]struct {
		flags  flags
		counts fields
	}{
		"page":     {flags{}, fields{"embedded_files": 8, "images": 4, "styles": 2, "scripts": 1, "fonts": 1, "frames": 1, "audio": 1, "videos": 1, "isolated": false}},
		"bare":     {all, fields{"embedded_files": 0, "images": 0, "styles": 0, "scripts": 0, "fonts": 0, "frames": 0, "audio": 0, "videos": 0, "isolated": false}},
		"isolated": {flags{"isolate": "true"}, fields{"embedded_files": 8, "images": 4, "isolated": true}},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, "x.html")
		dry := flags{"dry-run": "true"}
		for k, v := range tc.flags {
			dry[k] = v
		}
		want, err := os.ReadFile("client/testdata/" + name + ".real")
		if err != nil {
			t.Fatal(err)
		}
		v, plan := run(t, newCall(t, dry, input, output))
		if v.Exit != 0 || plan["overwrite"] != false || names(t, dir) != "" {
			t.Errorf("dry run of %s: %+v %v", name, v, plan)
		}
		v, data := run(t, newCall(t, tc.flags, input, output))
		got, _ := os.ReadFile(output)
		if v.Exit != 0 || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) {
			t.Fatalf("%s: %+v %v", name, v, data)
		}
		for key, count := range tc.counts {
			if data[key] != count || plan[key] != count {
				t.Errorf("%s: %s is %v, and %v in the plan, not %v", name, key, data[key], plan[key], count)
			}
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != "x.html" {
			t.Errorf("%s: wrong mode or leftover files: %s", name, names(t, dir))
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a run left %s", left)
	}
}

func TestLosses(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>a</p>")
	outside := writeFile(t, filepath.Join(t.TempDir(), "d.png"), "image")
	tool(t, answer(`<object data="b.png"></object><a href="file:///x">x</a>�`, "file:///gone/c.png (file not found)", "file://"+outside))
	v, data := run(t, newCall(t, flags{"allow-missing": "true"}, input, filepath.Join(dir, "x.html")))
	if v.Exit != 0 || data["missing_assets"] != 2 || data["local_links"] != 1 || data["replaced_characters"] != 1 || data["outside_files"] != 1 {
		t.Errorf("%+v %v", v, data)
	}
}

func TestPaths(t *testing.T) {
	tool(t, `[ -f "$page" ] || exit 8`)
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "file:", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-in/a.html", "-x.html", "-x.html"}, {"file:/a.html", "link/../y.html", "real/y.html"}, {"-a.html", "a: b?.html", "a: b?.html"},
	} {
		writeFile(t, tc.input, "<p>a</p>")
		if v, _ := run(t, newCall(t, flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, nil, "-a.html", "none/../z.html")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input, output := writeFile(t, filepath.Join(t.TempDir(), "a.html"), "<p>a</p>"), filepath.Join(dir, "x.html")
	tool(t, `echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'`)
	if v, _ := run(t, newCall(t, nil, input, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, flags{"force": "true"}, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" || names(t, dir) != "x.html" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x.html"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.html"), "<p>a</p>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return save(ctx, call)
		})
	}
}
