package beancount

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const fakeVersion = "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Beancount 3.2.3'; exit 0; fi\n"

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

func fake(t *testing.T, program, script string) string {
	t.Helper()
	dir := t.TempDir()
	file(t, filepath.Join(dir, "bean-"+program), fakeVersion+script)
	t.Setenv("PATH", dir)
	return dir
}

func fakeSet(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for program, script := range scripts {
		file(t, filepath.Join(dir, "bean-"+program), fakeVersion+script)
	}
	t.Setenv("PATH", dir)
	return dir
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrereqsAllCommands(t *testing.T) {
	dir := t.TempDir()
	in, out, docs := filepath.Join(dir, "ledger.bean"), filepath.Join(dir, "out.bean"), filepath.Join(dir, "docs")
	file(t, in, "2024-01-01 open Assets:Cash USD\n2024-01-02 * \"Lunch\" ^meal\n")
	if err := os.Mkdir(docs, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}

	t.Setenv("PATH", t.TempDir())
	for _, c := range []provider.Call{
		call(t, "format", in, out),
		call(t, "example", "1", "2020-01-01", "2020-12-31", out),
	} {
		providertest.Refuses(t, Provider, c, missing, dir)
	}
	for _, c := range []provider.Call{
		call(t, "check", in),
		call(t, "context", in, "2"),
		call(t, "linked", in, "^meal"),
		call(t, "region", in, "1:2"),
		call(t, "missing-open", in),
		call(t, "directories", in, docs),
	} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != missing.Lead || got.Exit != missing.Exit {
			t.Fatalf("%s: got %+v, want %+v", c.Path, got, missing)
		}
	}

	marker := filepath.Join(t.TempDir(), "check-ran")
	fake(t, "check", `: > '`+marker+`'; echo '{"errors":[{"message":"Invalid token","filename":"ledger.bean","lineno":1}]}'; exit 1`)
	for _, c := range []provider.Call{
		call(t, "context", in, "1"),
		call(t, "linked", in, "^meal"),
		call(t, "region", in, "1:1"),
		call(t, "missing-open", in),
		call(t, "directories", in, docs),
	} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != missing.Lead || got.Exit != missing.Exit {
			t.Fatalf("missing doctor %s: got %+v, want %+v", c.Path, got, missing)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("missing doctor %s executed bean-check before checking bean-doctor", c.Path)
		}
	}

	fake(t, "doctor", "exit 0")
	for _, c := range []provider.Call{
		call(t, "context", in, "1"),
		call(t, "linked", in, "^meal"),
		call(t, "region", in, "1:1"),
		call(t, "missing-open", in),
		call(t, "directories", in, docs),
	} {
		if got := registry(t).Decide(read(t.Context(), c)); got.Lead != missing.Lead || got.Exit != missing.Exit {
			t.Fatalf("missing check %s: got %+v, want %+v", c.Path, got, missing)
		}
	}
}

func TestEnvIsolation(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.bean")
	file(t, in, "Assets:Cash -5 USD\n")
	t.Setenv("LC_ALL", "fr_CA.UTF-8")
	t.Setenv("BEANCOUNT_DISABLE_LOAD_CACHE", "0")
	t.Setenv("BEANCOUNT_LOAD_CACHE_FILENAME", "/tmp/stale.picklecache")
	guard := `[ "$LC_ALL" = C ] && [ "$BEANCOUNT_DISABLE_LOAD_CACHE" = 1 ] && [ -z "${BEANCOUNT_LOAD_CACHE_FILENAME+x}" ] || exit 9` + "\n"
	fakeSet(t, map[string]string{
		"check":   guard + `echo '{"errors":[]}'`,
		"doctor":  guard + `exit 0`,
		"format":  guard + `echo 'Assets:Cash -5 USD'`,
		"example": guard + `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
	})
	for _, c := range []provider.Call{
		call(t, "check", in),
		call(t, "missing-open", in),
		call(t, "format", in, filepath.Join(dir, "fmt.bean")),
		call(t, "example", "1", "2020-01-01", "2020-12-31", filepath.Join(dir, "ex.bean")),
	} {
		if got := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); got.Exit != 0 {
			t.Fatalf("%s env isolation failed: %+v", c.Path, got)
		}
	}
}

func TestStdoutModes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.bean")
	file(t, in, "Assets:Cash -5 USD\n")
	fakeSet(t, map[string]string{
		"check":   `echo '{"errors":[]}'`,
		"doctor":  `exit 0`,
		"format":  `echo 'Assets:Cash -5 USD'`,
		"example": `printf ';; THIS FILE HAS BEEN AUTO-GENERATED.\n;; Dates: 2020-01-01 - 2020-12-31\n2020-01-02 * "Lunch"\n* Cash\n'`,
	})
	cases := []struct {
		call        provider.Call
		wantPending string
	}{
		{call: call(t, "check", in)},
		{call: call(t, "missing-open", in)},
		{call: func() provider.Call {
			c := call(t, "format", in, filepath.Join(dir, "dry-fmt.bean"))
			c.Flags = map[string]string{"dry-run": "true"}
			return c
		}(), wantPending: "format.verify"},
		{call: call(t, "format", in, filepath.Join(dir, "run-fmt.bean"))},
		{call: func() provider.Call {
			c := call(t, "example", "1", "2020-01-01", "2020-12-31", filepath.Join(dir, "dry-ex.bean"))
			c.Flags = map[string]string{"dry-run": "true"}
			return c
		}(), wantPending: "example.generate"},
		{call: call(t, "example", "1", "2020-01-01", "2020-12-31", filepath.Join(dir, "run-ex.bean"))},
	}
	for i, tc := range cases {
		var jb bytes.Buffer
		jc := tc.call
		jc.JSON = true
		jc.Stdout = &jb
		out := Provider.Handlers[jc.Path](t.Context(), jc)
		if got := registry(t).Decide(out); got.Exit != 0 || jb.Len() != 0 {
			t.Fatalf("case %d json %s: verdict=%+v stdout=%q", i, jc.Path, got, jb.String())
		}
		if tc.wantPending != "" {
			data, _ := out.Data.(fields)
			checks, _ := data["pending_checks"].([]provider.PendingCheck)
			if len(checks) < 2 || checks[1].ID != tc.wantPending {
				t.Fatalf("case %d pending_checks=%+v, want %s", i, checks, tc.wantPending)
			}
		}
		if tc.call.Flags["dry-run"] != "true" && (tc.call.Path == "beancount format" || tc.call.Path == "beancount example") {
			_ = os.Remove(tc.call.Args[len(tc.call.Args)-1])
		}
		var hb bytes.Buffer
		hc := tc.call
		hc.Stdout = &hb
		if got := registry(t).Decide(Provider.Handlers[hc.Path](t.Context(), hc)); got.Exit != 0 {
			t.Fatalf("case %d human %s: %+v", i, hc.Path, got)
		}
		if strings.TrimSpace(hb.String()) == "" || strings.HasSuffix(hb.String(), "\n\n") {
			t.Fatalf("case %d human %s bad stdout: %q", i, hc.Path, hb.String())
		}
	}
}
