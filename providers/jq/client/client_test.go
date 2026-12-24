package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

// echoJQ puts a jq on PATH that prints its arguments, one per line, as JSON strings.
func echoJQ(t *testing.T) Client {
	t.Helper()
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	fakeJQ(t, `for a in "$@"; do printf '"%s"\n' "$a"; done; printf '"HOME=%s"\n"COLORS=%s"\n' "$HOME" "$JQ_COLORS"`)
	return Client{Manifest: manifest}
}

func fakeJQ(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo jq-1.8.2; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "jq"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestArgumentsAndEnvironment(t *testing.T) {
	c := echoJQ(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("JQ_COLORS", "zz")
	put(t, filepath.Join(home, ".jq"), "def map(f): 1;")
	t.Chdir(t.TempDir())
	put(t, "-in.json", "1\n")
	put(t, "a b;$(date).json", "2\n")
	if err := os.Mkdir("-lib", 0o700); err != nil {
		t.Fatal(err)
	}
	values, err := c.Values(t.Context(), provider.Call{Path: "jq query"}, Request{
		Mode: Query, Filter: "-.a", Inputs: []string{"-in.json", "a b;$(date).json"}, Slurp: true, Library: "-lib",
		Text: []string{"t=a=b"}, JSON: []string{"j=1"}, JSONFiles: []string{"f=-in.json"}, TextFiles: []string{"r=-in.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range values {
		got = append(got, strings.Trim(string(v), `"`))
	}
	want := []string{
		"-M", "-c", "-s", "-L", "./-lib", "--arg", "t", "a=b", "--argjson", "j", "1",
		"--slurpfile", "f", "-in.json", "--rawfile", "r", "-in.json", "--", "-.a", "./-in.json", "a b;$(date).json",
		"HOME=/dev/null", "COLORS=",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestLinkedPathsKeepTheirMeaning(t *testing.T) {
	c := echoJQ(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real/deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "real/in"), "1\n")
	t.Chdir(dir)
	call := provider.Call{Path: "jq transform"}
	res, err := c.Write(t.Context(), call, Request{Mode: Transform, Filter: ".", Inputs: []string{"link/../in"}, Output: "link/../-out"})
	if err != nil || res.Count == 0 {
		t.Fatalf("got %+v, %v", res, err)
	}
	if _, err := os.Stat("real/-out"); err != nil {
		t.Fatal(err)
	}
	var missing *FileNotFoundError
	_, err = c.Write(t.Context(), call, Request{Mode: Transform, Filter: ".", Inputs: []string{"nope/../in"}, Output: "x"})
	if !errors.As(err, &missing) {
		t.Fatalf("missing parent: got %v", err)
	}
}

func TestWritesRefuseTruncatedOutput(t *testing.T) {
	c := echoJQ(t)
	for name, tc := range map[string]struct {
		mode Mode
		nul  bool
		out  string
	}{
		"value":        {Transform, false, `{"a":`},
		"line break":   {Build, false, `1`},
		"text":         {Text, false, `cut`},
		"text for NUL": {Text, true, `cut\n`},
		"record":       {Seq, false, `\0361\n\036{"a"`},
	} {
		t.Run(name, func(t *testing.T) {
			fakeJQ(t, "printf '"+tc.out+"'")
			dir := t.TempDir()
			in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
			put(t, in, "\x1e1\n")
			put(t, out, "kept")
			var inputs []string
			if tc.mode != Build {
				inputs = []string{in}
			}
			_, err := c.Write(t.Context(), provider.Call{Path: "jq transform"}, Request{Mode: tc.mode, NUL: tc.nul, Filter: ".", Inputs: inputs, Output: out, Force: true})
			var runtime *RuntimeError
			if !errors.As(err, &runtime) {
				t.Fatalf("got %v", err)
			}
			entries, _ := os.ReadDir(dir)
			if text, _ := os.ReadFile(out); string(text) != "kept" || len(entries) != 2 {
				t.Fatalf("destination %q, %d entries", text, len(entries))
			}
		})
	}
}

func TestNewFileFollowsUmaskAndLosesTheRace(t *testing.T) {
	c := echoJQ(t)
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	out := filepath.Join(t.TempDir(), "out")
	req := Request{Mode: Build, Filter: "1", Output: out}
	if _, err := c.Write(t.Context(), provider.Call{Path: "jq build"}, req); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	raced := filepath.Join(t.TempDir(), "raced")
	fakeJQ(t, "echo first > '"+raced+"'; echo 1")
	req.Output = raced
	_, err := c.Write(t.Context(), provider.Call{Path: "jq build"}, req)
	var occupied *OverwriteRequiredError
	if !errors.As(err, &occupied) {
		t.Fatalf("got %v", err)
	}
	if text, _ := os.ReadFile(raced); string(text) != "first\n" {
		t.Fatalf("raced file holds %q", text)
	}
}

func TestReadRecords(t *testing.T) {
	for text, want := range map[string]int64{
		"": 0, "\x1e1\n": 1, "\x1e{\"a\":1}\n\x1e[]\n": 2,
		"1\n": -1, "\x1e1": -1, "\x1e\x1e1\n": -1, "\x1e1 2\n": -1, "\x1e{\n\x1e1\n": -1,
	} {
		got, err := readRecords(strings.NewReader(text))
		if (err != nil) != (want < 0) || err == nil && got != want {
			t.Errorf("%q: got %d, %v", text, got, err)
		}
	}
}
