package rmlint

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLocalRefusals(t *testing.T) {
	c := fixture(t)
	fake(t, "exit 9")
	if err := os.Mkdir("tree", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tree", "alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("tree/original", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("executable", []byte("keep"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"script", "duplicate-directories", "empty-directories"} {
		c.Path = "rmlint " + mode

		c.Flags = map[string]string{"force": "true"}
		paths := []string{"tree/original", "alias/new"}
		if mode == "script" {
			paths = append(paths, "executable")
		}
		for _, path := range paths {
			c.Args = []string{"tree", path}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, ".")
		}
	}
}

func TestMalformedUtilityResults(t *testing.T) {
	for _, tc := range []struct {
		mode, body string
		args       []string
	}{
		{"hash", "echo invalid", []string{"-input"}},
		{"equal", "echo failed >&2; exit 1", []string{"-input", "-input"}},
		{"script", "echo incomplete > \"${6#sh:}\"; echo '" + clean + "'", []string{"-input", "out"}},
	} {
		c := fixture(t)
		c.Path = "rmlint " + tc.mode
		c.Args = tc.args
		fake(t, tc.body)
		if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
		if _, err := os.Stat("out"); !os.IsNotExist(err) {
			t.Fatal("published malformed report", err)
		}
	}
}
