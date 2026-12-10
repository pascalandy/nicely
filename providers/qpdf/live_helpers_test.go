package qpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// livePrefix starts the name of each folder that a live test creates in
// the test target, a scratch folder that NCLY_TEST_TARGET names.
const livePrefix = "qpdf-live-"

// liveDir returns a new folder in the test target, with the fixtures, and
// skips the test when NCLY_TEST_TARGET is unset, so just check stays
// offline. It removes the folders of earlier runs first, and its own at
// the end.
func liveDir(t *testing.T) (string, map[string]string) {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("NCLY_TEST_TARGET names no test target")
	}
	old, _ := filepath.Glob(filepath.Join(target, livePrefix+t.Name()+"-*"))
	for _, dir := range old {
		_ = os.RemoveAll(dir)
	}
	dir, err := os.MkdirTemp(target, livePrefix+t.Name()+"-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir, fixtures(t, dir)
}

// result is the answer of one call of ncly.
type result struct {
	exit   int
	data   map[string]any
	stdout string
}

// code returns the code of the first error of a failed answer.
func (r result) code() string {
	errs, _ := r.data["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	first, _ := errs[0].(map[string]any)
	code, _ := first["code"].(string)
	return code
}

// ncly runs ncly qpdf with args in dir, in machine mode, within 120 seconds.
// It runs the real ncly of PATH, never qpdf, which only the client runs.
func ncly(t *testing.T, dir string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ncly", append([]string{"qpdf"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NCLY_JSON=1", "NCLY_NO_INPUT=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := result{stdout: stdout.String()}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		r.exit = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("ncly qpdf %s: %v", strings.Join(args, " "), err)
	}
	answer := stdout.Bytes()
	if r.exit != 0 {
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		answer = []byte(lines[len(lines)-1])
	}
	if json.Unmarshal(answer, &r.data) != nil {
		r.data = map[string]any{}
	}
	return r
}

// ok runs ncly qpdf with args and requires exit 0.
func ok(t *testing.T, dir string, args ...string) result {
	t.Helper()
	r := ncly(t, dir, args...)
	if r.exit != 0 {
		t.Fatalf("ncly qpdf %s: exit %d, %v", strings.Join(args, " "), r.exit, r.data)
	}
	return r
}

// fails requires the exit and the code of the first error of r.
func fails(t *testing.T, r result, exit int, code string) {
	t.Helper()
	if r.exit != exit || r.code() != code {
		t.Fatalf("got exit %d and %q, want exit %d and %q: %v", r.exit, r.code(), exit, code, r.data)
	}
}

// at returns the value at the path of keys and indexes in v.
func at(v any, path ...any) any {
	for _, p := range path {
		switch key := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[key]
		case int:
			a, _ := v.([]any)
			if key >= len(a) {
				return nil
			}
			v = a[key]
		}
	}
	return v
}

// equal requires at(r.data, path...) to equal want, as JSON decodes it.
func equal(t *testing.T, r result, want any, path ...any) {
	t.Helper()
	got := at(r.data, path...)
	if n, isInt := want.(int); isInt {
		want = float64(n)
	}
	if got != want {
		t.Fatalf("at %v: got %v, want %v, in %v", path, got, want, r.data)
	}
}

// pages returns the page count of pdf.
func pages(t *testing.T, dir, pdf string, extra ...string) int {
	t.Helper()
	n, _ := at(ok(t, dir, append([]string{"pages", "count", pdf}, extra...)...).data, "pages").(float64)
	return int(n)
}

// object returns the value of an object of pdf, as qpdf object show gives it.
func object(t *testing.T, dir, pdf, obj string) string {
	t.Helper()
	v, _ := ok(t, dir, "object", "show", pdf, obj).data["value"].(string)
	return v
}

// page returns the object number of page n of pdf, from qpdf pages list.
func page(t *testing.T, dir, pdf string, n int) string {
	t.Helper()
	ref, _ := at(ok(t, dir, "pages", "list", pdf).data, "pages", n-1, "object").(string)
	return strings.Fields(ref)[0]
}

// contents returns the count of content streams of page n of pdf.
func contents(t *testing.T, dir, pdf string, n int) int {
	t.Helper()
	list, _ := at(ok(t, dir, "pages", "list", pdf).data, "pages", n-1, "contents").([]any)
	return len(list)
}

// exported writes the qpdf JSON of pdf, with the keys of only, and decodes it.
func exported(t *testing.T, dir, pdf string, only ...string) map[string]any {
	t.Helper()
	out := filepath.Join(dir, "export-"+filepath.Base(pdf)+".json")
	args := []string{"json", "export", pdf, "-o", out, "--force"}
	for _, key := range only {
		args = append(args, "--only", key)
	}
	ok(t, dir, args...)
	return decodeFile(t, out)
}

// decodeFile decodes the JSON object of a file.
func decodeFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// read returns the bytes of a file.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// has requires text to hold part, or to lack it when want is false.
func has(t *testing.T, text, part string, want bool) {
	t.Helper()
	if strings.Contains(text, part) != want {
		t.Fatalf("contains %q: got %v, want %v, in %.400q", part, !want, want, text)
	}
}

// writeCase is one call of a command that writes, with the qpdf options
// that its dry run must show, and the check of its result.
type writeCase struct {
	id    string
	args  []string
	flags []string
	check func(t *testing.T, r result)
}

// runWrites runs each case: its dry run first, which must name each of its
// flags in the invocation, then the call, and then its check.
func runWrites(t *testing.T, dir string, cases []writeCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			plan := ok(t, dir, append(slices.Clone(c.args), "--dry-run")...)
			words, _ := plan.data["invocation"].([]any)
			for _, f := range c.flags {
				if !slices.ContainsFunc(words, func(w any) bool { s, _ := w.(string); return s == f || strings.HasPrefix(s, f+"=") }) {
					t.Fatalf("the invocation %v lacks %s", words, f)
				}
			}
			c.check(t, ok(t, dir, c.args...))
		})
	}
}

// contentOfPage returns the object number of the first content stream of
// page n of pdf.
func contentOfPage(t *testing.T, dir, pdf string, n int) string {
	t.Helper()
	ref, _ := at(ok(t, dir, "pages", "list", pdf).data, "pages", n-1, "contents", 0).(string)
	return ref[:len(ref)-4]
}

// passwordFiles writes the user password secret and the owner password
// owner in two files of dir, and returns their paths.
func passwordFiles(t *testing.T, dir string) (string, string) {
	t.Helper()
	pw, opw := filepath.Join(dir, "pw.txt"), filepath.Join(dir, "opw.txt")
	for path, text := range map[string]string{pw: "secret\n", opw: "owner\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return pw, opw
}
