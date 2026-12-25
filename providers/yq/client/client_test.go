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

func fakeYQ(t *testing.T, body string) Client {
	t.Helper()
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'yq version v4.54.1'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "yq"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return Client{Manifest: manifest}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestArgumentsBlockActiveContent(t *testing.T) {
	c := fakeYQ(t, `for a in "$@"; do printf '"%s"\0' "$a"; done`)
	t.Chdir(t.TempDir())
	put(t, "-in.yaml", "a: 1\n")
	put(t, "a b;$(date).yaml", "a: 2\n")
	values, err := c.Query(t.Context(), provider.Call{Path: "yq query"}, Request{Expression: "-1", Inputs: []string{"-in.yaml", "a b;$(date).yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range values {
		got = append(got, strings.Trim(string(v), `"`))
	}
	want := []string{
		"eval", "-M", "--security-disable-env-ops", "--security-disable-file-ops", "--yaml-fix-merge-anchor-to-spec",
		"-o=json", "-p=yaml", "-0", "-I0", "--expression=-1", "--", "./-in.yaml", "a b;$(date).yaml",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestPrivateFolderIsRemoved(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	c := fakeYQ(t, `: > "$TMPDIR/left"; echo "Error: boom" >&2; exit 1`)
	in := filepath.Join(t.TempDir(), "in.yaml")
	put(t, in, "a: 1\n")
	_, err := c.Query(t.Context(), provider.Call{Path: "yq query"}, Request{Inputs: []string{in}})
	var failed *ExpressionFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("got %v", err)
	}
	if entries, _ := os.ReadDir(scratch); len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

func TestPathsKeepTheirMeaning(t *testing.T) {
	c := fakeYQ(t, `case "$*" in *'-0 -r=false'*) printf 'a: 1\0';; *) echo 'a: 1';; esac`)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real/deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "real/in.yaml"), "a: 1\n")
	t.Chdir(dir)
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	req := Request{Expression: ".", Inputs: []string{"link/../in.yaml"}, Output: "link/../-out.yaml"}
	if res, err := c.Transform(t.Context(), provider.Call{Path: "yq transform"}, req); err != nil || !res.Complete || res.Bytes != 5 {
		t.Fatalf("got %+v, %v", res, err)
	}
	if info, err := os.Stat("real/-out.yaml"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("got %v, %v", info, err)
	}
}

func TestNewFileLosesTheRace(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.yaml")
	c := fakeYQ(t, `case "$*" in *'-0 -r=false'*) printf 'a: 1\0';; *) echo first > '`+out+`'; echo 'a: 1';; esac`)
	_, err := c.Build(t.Context(), provider.Call{Path: "yq build"}, Request{Expression: ".a = 1", Output: out})
	var occupied *OverwriteRequiredError
	if !errors.As(err, &occupied) {
		t.Fatalf("got %v", err)
	}
	if text, _ := os.ReadFile(out); string(text) != "first\n" {
		t.Fatalf("the file holds %q", text)
	}
}

// TestStderrRules reads each message from the saved runs, so that no pattern lacks a source.
func TestStderrRules(t *testing.T) {
	source, err := os.ReadFile("../sources/yq-experiments.txt")
	if err != nil {
		t.Fatal(err)
	}
	review, err := os.ReadFile("../sources/yq-review-runs.txt")
	if err != nil {
		t.Fatal(err)
	}
	source = append(source, review...)
	for _, rule := range stderrRules {
		if !strings.Contains(string(source), rule.text) {
			t.Errorf("no saved run prints %q", rule.text)
		}
	}
	for message, want := range map[string]string{
		"Error: bad file './-b.yaml': cut\n":                                         "invalid input: -b.yaml: cut",
		"Error: '==' expects 2 args but there is 1\n":                                "invalid expression: '==' expects 2 args but there is 1",
		"Error: system operations are disabled, use x\n":                             "invalid expression: system operations are disabled, use x",
		"Error: csv encoding only works for arrays, got: !!map\n":                    "unsupported output: csv encoding only works for arrays, got: !!map",
		"Error: json: error calling MarshalJSON for type *yqlib.CandidateNode: no\n": "unsupported output: no",
		"Error: boom.\n": "expression failed: boom",
		"boom\n":         "yq runtime error: unexpected exit 1",
	} {
		if got := mapFailure([]string{"a.yaml", "-b.yaml"}, 1, []byte(message)); got.Error() != want {
			t.Errorf("%q: got %q", message, got)
		}
	}
}

func TestRoundedNumber(t *testing.T) {
	for text, want := range map[string]string{
		`{"a":[1,-2.50,1e100,0.1,0,-0.0,9007199254740992]}`: "",
		`[9007199254740993]`:       "9007199254740993",
		`[0.12345678901234567890]`: "0.12345678901234567890",
		`[1e999]`:                  "1e999",
		`[1e-999999999]`:           "1e-999999999",
		`{"a":`:                    "",
	} {
		if got := roundedNumber([]byte(text)); got != want {
			t.Errorf("%s: got %q", text, got)
		}
	}
}

func TestFrontMatterOffset(t *testing.T) {
	for text, want := range map[string]int{
		"---\na: 1\n---\nb": 9, "---\r\na: 1\r\n---\r\nb": 11, "---\n---\n": 4, "--- \na: 1\n---": 10,
		"": -1, "# a\n": -1, "---\na: 1\n": -1, "---\na: |\n---- x\n---\n": -1,
	} {
		got, err := frontMatter("x", []byte(text))
		if (err != nil) != (want < 0) || err == nil && got != want {
			t.Errorf("%q: got %d, %v", text, got, err)
		}
	}
}

func TestHolds(t *testing.T) {
	for _, tc := range []struct {
		want, got string
		single    bool
		same      bool
	}{
		{"{a: 1, b: [x, 2]}", `{b: ["x", "2"], a: "1"}`, false, true},
		{"{a: 0x1F, b: 1.50}", "{a: 31, b: 1.5}", false, true},
		{"{a: ~, b: True}", `{a: "null", b: "true"}`, false, true},
		{"{a: [1]}", "{a: 1}", true, true},
		{"{a: [1]}", "{a: 1}", false, false},
		{"{a: 1, b: 2}", "{a: 1}", false, false},
		{"{a: 1}", "{b: 1}", false, false},
		{"{a: x}", "{a: y}", false, false},
		{"[1, 2]", "[2, 1]", false, false},
		{`{a: "1"}`, `{a: "1.0"}`, false, false},
	} {
		want, err := parseYAML([]byte(tc.want))
		if err != nil {
			t.Fatal(err)
		}
		got, err := parseYAML([]byte(tc.got))
		if err != nil {
			t.Fatal(err)
		}
		if holds(want[0], got[0], tc.single) != tc.same {
			t.Errorf("%s and %s: want %v", tc.want, tc.got, tc.same)
		}
	}
}

func TestShellHolds(t *testing.T) {
	want, err := parseYAML([]byte("{a_b: 1, a: {b: 2}}"))
	if err != nil {
		t.Fatal(err)
	}
	if shellHolds([]byte("a_b=1\na_b=2\n"), want[0]) || !shellHolds([]byte("a_b=1\na__b=2\n"), want[0]) {
		t.Fatal("two values with one name must not count twice")
	}
}

func TestSplitReportsPublishedFiles(t *testing.T) {
	dir := t.TempDir()
	taken := filepath.Join(dir, "b")
	put(t, taken, "other writer")
	files := []SplitFile{
		{data: []byte("a\n"), dest: destination{path: filepath.Join(dir, "a")}},
		{data: []byte("b\n"), dest: destination{path: taken}},
	}
	done, err := publish(files)
	var occupied *OverwriteRequiredError
	if !errors.As(err, &occupied) || len(done) != 1 || done[0].Bytes != 2 {
		t.Fatalf("got %+v, %v", done, err)
	}
	if text, _ := os.ReadFile(taken); string(text) != "other writer" {
		t.Fatalf("the file holds %q", text)
	}
}
