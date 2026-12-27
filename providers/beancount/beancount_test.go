package beancount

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

func call(t *testing.T, job string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "beancount " + job, Args: args, Printer: bundle.Printer("en")}
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func file(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o700); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, program, script string) {
	t.Helper()
	dir := t.TempDir()
	file(t, filepath.Join(dir, "bean-"+program), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Beancount 3.2.3'; exit 0; fi\n"+script)
	t.Setenv("PATH", dir)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	in, out := dir+"/ledger", dir+"/out"
	file(t, in, "original\n")
	t.Setenv("PATH", t.TempDir())
	missing := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, c := range []provider.Call{call(t, "format", in, out), call(t, "example", "1", "2020-01-01", "2020-12-31", out)} {
		providertest.Refuses(t, Provider, c, missing, dir)
	}
	for _, c := range []provider.Call{call(t, "check", in), call(t, "missing-open", in)} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != missing.Lead || got.Exit != missing.Exit {
			t.Fatal(got)
		}
	}
	fake(t, "format", "exit 1")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, c := range []provider.Call{call(t, "format", in, in), call(t, "format", in, dir+"/absent/../out"), call(t, "example", "1", "2020-12-31", "2020-01-01", out)} {
		providertest.Refuses(t, Provider, c, usage, dir)
	}
	file(t, out, "keep")
	c := call(t, "format", in, out)
	c.JSON = true
	if got := registry(t).Decide(write(t.Context(), c)); got.Lead != contract.ConfirmationRequired || got.Exit != 2 {
		t.Fatal(got)
	}
}

func TestMalformed(t *testing.T) {
	dir := t.TempDir()
	in, out := dir+"/in", dir+"/out"
	file(t, in, "first\nsecond\n")
	for _, v := range []struct {
		job, script string
		args        []string
	}{
		{"format", "echo first", []string{in, out}},
		{"example", "echo partial", []string{"4", "2020-01-01", "2020-12-31", out}},
		{"check", "echo '{}'", []string{in}},
		{"check", "echo '{\"errors\":[{}]}'; exit 1", []string{in}},
		{"check", "exit 19", []string{in}},
		{"doctor", "echo truncated", []string{in, "2"}},
	} {
		fake(t, v.job, v.script)
		job := v.job
		if job == "doctor" {
			job = "context"
			file(t, filepath.Join(os.Getenv("PATH"), "bean-check"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo Beancount 3.2.3; exit 0; fi\necho '{\"errors\":[]}'\n")
		}
		c := call(t, job, v.args...)
		got := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c))
		if got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatal(job, got)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestFormat(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file(t, "-ledger", "Assets:Cash -5 USD\n")
	fake(t, "format", `[ "$1" = ./-ledger ] || exit 1
echo 'Assets:Cash    -5 USD'`)
	c := call(t, "format", "-ledger", "result")
	var b bytes.Buffer
	c.Stdout = &b
	if got := registry(t).Decide(write(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
	data, err := os.ReadFile("result")
	if err != nil || string(data) != "Assets:Cash    -5 USD\n" || !strings.Contains(b.String(), "Wrote") {
		t.Fatal(err, string(data), b.String())
	}
}

func TestCancellation(t *testing.T) {
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := t.TempDir() + "/started"
		fake(t, "format", "touch_marker='"+marker+"'\n: > \"$touch_marker\"\nexec /bin/sleep 30")
		dir := t.TempDir()
		file(t, dir+"/in", "ledger")
		c := call(t, "format", dir+"/in", dir+"/out")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return write(ctx, c) })
	}
}

func TestFormatWithoutFinalNewline(t *testing.T) {
	dir := t.TempDir()
	file(t, dir+"/in", "Assets:Cash -5 USD")
	fake(t, "format", "echo 'Assets:Cash    -5 USD'")
	c := call(t, "format", dir+"/in", dir+"/out")
	if got := registry(t).Decide(write(t.Context(), c)); got.Exit != 0 {
		t.Fatal(got)
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file(t, "input", "original\n")
	fake(t, "format", "echo competing > output\necho original")
	c := call(t, "format", "input", "output")
	got := registry(t).Decide(write(t.Context(), c))
	data, err := os.ReadFile("output")
	if got.Lead != contract.Runtime || err != nil || string(data) != "competing\n" {
		t.Fatal(got, err, string(data))
	}
}

func TestReportBounds(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	path := t.TempDir() + "/ledger"
	for _, body := range []string{"one\ntwo", "one\ntwo\n"} {
		file(t, path, body)
		for job, sel := range map[string]string{"context": "999", "linked": "3", "region": "2:3"} {
			c := call(t, job, path, sel)
			if got := registry(t).Decide(read(t.Context(), c)); got.Lead != contract.UsageInvalid {
				t.Fatal(job, got)
			}
		}
	}
}

func TestPartialLedger(t *testing.T) {
	path := t.TempDir() + "/ledger"
	file(t, path, "first\nsecond\n")
	fake(t, "check", `echo '{"errors":[{"message":"Transaction does not balance: (-1 USD)","filename":"ledger","lineno":1},{"message":"Invalid token","filename":"ledger","lineno":2}]}'; exit 1`)
	for _, c := range []provider.Call{call(t, "context", path, "1"), call(t, "linked", path, "#food"), call(t, "region", path, "1:2"), call(t, "missing-open", path)} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != contract.UsageInvalid {
			t.Fatal(c.Path, got)
		}
	}
}

func TestReportsAllowAccountingFindings(t *testing.T) {
	for _, tc := range []struct{ name, message string }{
		{"unbalanced", "Transaction does not balance: (-1 USD)"},
		{"balance", "Balance failed for 'Assets:Cash': expected 0 USD != accumulated -5 USD (5 too little)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/ledger"
			file(t, path, "entry\n")
			fake(t, "doctor", "echo '** Transaction Id'\necho '** Balances after transaction'\necho 'Assets:Cash -5 USD'")
			file(t, filepath.Join(os.Getenv("PATH"), "bean-check"), `#!/bin/sh
if [ "$1" = --version ]; then echo 'Beancount 3.2.3'; exit 0; fi
printf '{"errors":[{"message":"%s","filename":"ledger","lineno":1}]}\n' "$FINDING"
exit 1
`)
			t.Setenv("FINDING", tc.message)
			c := call(t, "context", path, "1")
			var b bytes.Buffer
			c.Stdout = &b
			if got := registry(t).Decide(read(t.Context(), c)); got.Exit != 0 || !strings.Contains(b.String(), "Assets:Cash -5 USD") {
				t.Fatal(got, b.String())
			}
		})
	}
}

func TestDirectoryInputs(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "book.bean")
	file(t, ledger, "2024-01-01 open Assets:Cash USD\n")
	t.Setenv("PATH", t.TempDir())
	for _, root := range []string{ledger, filepath.Join(dir, "absent"), dir} {
		want := contract.ExitCode(2)
		if root == dir {
			want = 78
		}
		got := read(t.Context(), call(t, "directories", ledger, dir, root))
		if registry(t).Decide(got).Exit != want {
			t.Fatalf("%s: %+v", root, got)
		}
	}
}
