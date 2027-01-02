package beancount

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestMalformedAndStderrExit0(t *testing.T) {
	dir := t.TempDir()
	in, out, docs := filepath.Join(dir, "in.bean"), filepath.Join(dir, "out.bean"), filepath.Join(dir, "docs")
	file(t, in, "first\nsecond\n")
	if err := os.Mkdir(docs, 0o700); err != nil {
		t.Fatal(err)
	}
	okCheck := `echo '{"errors":[]}'`
	okExample := `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`
	cases := []struct {
		name, job string
		scripts   map[string]string
		args      []string
	}{
		{"format-truncated", "format", map[string]string{"format": "echo first"}, []string{in, out}},
		{"format-bad-utf8", "format", map[string]string{"format": `printf 'first\nsecond\377\n'`}, []string{in, out}},
		{"format-trailing-bytes", "format", map[string]string{"format": `printf 'first\nsecond\nextra\n'`}, []string{in, out}},
		{"format-stderr-exit0", "format", map[string]string{"format": `printf 'first\nsecond\n'; echo warn >&2`}, []string{in, out}},
		{"example-truncated", "example", map[string]string{"example": "echo partial"}, []string{"4", "2020-01-01", "2020-12-31", out}},
		{"example-no-newline", "example", map[string]string{"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash'`}, []string{"4", "2020-01-01", "2020-12-31", out}},
		{"example-bad-utf8", "example", map[string]string{"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "\377"\n* Cash\n'`}, []string{"4", "2020-01-01", "2020-12-31", out}},
		{"example-stderr-exit0", "example", map[string]string{"example": okExample + "; echo warn >&2"}, []string{"4", "2020-01-01", "2020-12-31", out}},
		{"check-empty-obj", "check", map[string]string{"check": "echo '{}'"}, []string{in}},
		{"check-bad-diag", "check", map[string]string{"check": `echo '{"errors":[{}]}'; exit 1`}, []string{in}},
		{"check-exit-19", "check", map[string]string{"check": "exit 19"}, []string{in}},
		{"check-bad-utf8", "check", map[string]string{"check": `printf '{"errors":[]}\377'`}, []string{in}},
		{"check-stderr-exit0", "check", map[string]string{"check": okCheck + "; echo warn >&2"}, []string{in}},
		{"context-truncated", "context", map[string]string{"check": okCheck, "doctor": "echo truncated"}, []string{in, "2"}},
		{"context-stderr-exit0", "context", map[string]string{"check": okCheck, "doctor": `printf '** Transaction Id\n** Balances after transaction\n'; echo warn >&2`}, []string{in, "2"}},
		{"linked-truncated", "linked", map[string]string{"check": okCheck, "doctor": "echo truncated"}, []string{in, "^meal"}},
		{"linked-stderr-exit0", "linked", map[string]string{"check": okCheck, "doctor": `printf 'row\nNet Income: (-5 USD)\n'; echo warn >&2`}, []string{in, "^meal"}},
		{"region-truncated", "region", map[string]string{"check": okCheck, "doctor": "echo truncated"}, []string{in, "1:2"}},
		{"region-stderr-exit0", "region", map[string]string{"check": okCheck, "doctor": `printf 'row\nNet Income: (-5 USD)\n'; echo warn >&2`}, []string{in, "1:2"}},
		{"missing-open-bad", "missing-open", map[string]string{"check": okCheck, "doctor": "echo 'not an open line'"}, []string{in}},
		{"missing-open-stderr-exit0", "missing-open", map[string]string{"check": okCheck, "doctor": "echo warn >&2"}, []string{in}},
		{"directories-bad", "directories", map[string]string{"check": okCheck, "doctor": "echo 'unexpected'"}, []string{in, docs}},
		{"directories-bad-utf8", "directories", map[string]string{"check": okCheck, "doctor": `printf "ERROR: Invalid directory 'a': no corresponding account '\377'\n"`}, []string{in, docs}},
		{"directories-stderr-exit0", "directories", map[string]string{"check": okCheck, "doctor": "echo warn >&2"}, []string{in, docs}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeSet(t, tc.scripts)
			c := call(t, tc.job, tc.args...)
			got := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c))
			if got.Lead != contract.Runtime || got.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v, want RUNTIME/1", got)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("output was published on failure: %v", err)
			}
		})
	}
}

func TestReportBoundsAndFindings(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	path := t.TempDir() + "/ledger"
	for _, body := range []string{"one\ntwo", "one\ntwo\n"} {
		file(t, path, body)
		for job, sel := range map[string]string{"context": "999", "linked": "3", "region": "2:3"} {
			c := call(t, job, path, sel)
			if got := registry(t).Decide(read(t.Context(), c)); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
				t.Fatal(job, got)
			}
		}
	}
	fakeSet(t, map[string]string{
		"check":  `echo '{"errors":[{"message":"Transaction does not balance: (-1 USD)","filename":"ledger","lineno":1},{"message":"Invalid token","filename":"ledger","lineno":2}]}'; exit 1`,
		"doctor": "exit 0",
	})
	for _, c := range []provider.Call{call(t, "context", path, "1"), call(t, "linked", path, "#food"), call(t, "region", path, "1:2"), call(t, "missing-open", path)} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
			t.Fatal(c.Path, got)
		}
	}
	for _, msg := range []string{
		"Transaction does not balance: (-1 USD)",
		"Balance failed for 'Assets:Cash': expected 0 USD != accumulated -5 USD (5 too little)",
	} {
		fakeSet(t, map[string]string{
			"doctor": "echo '** Transaction Id'\necho '** Balances after transaction'\necho 'Assets:Cash -5 USD'",
			"check":  `printf '{"errors":[{"message":"%s","filename":"ledger","lineno":1}]}\n' "$FINDING"; exit 1`,
		})
		t.Setenv("FINDING", msg)
		c := call(t, "context", path, "1")
		var b bytes.Buffer
		c.Stdout = &b
		if got := registry(t).Decide(read(t.Context(), c)); got.Exit != 0 || !strings.Contains(b.String(), "Assets:Cash -5 USD") {
			t.Fatal(got, b.String())
		}
	}
}

func TestDirectoryInputs(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "book.bean")
	file(t, ledger, "2024-01-01 open Assets:Cash USD\n")
	t.Setenv("PATH", t.TempDir())
	for _, root := range []string{ledger, filepath.Join(dir, "absent"), dir} {
		want := contract.ExitUsage
		if root == dir {
			want = contract.ExitHuman
		}
		got := read(t.Context(), call(t, "directories", ledger, dir, root))
		if registry(t).Decide(got).Exit != want {
			t.Fatalf("%s: %+v", root, got)
		}
	}
}
