package rmlint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestForce(t *testing.T) {
	c := fixture(t)
	fake(t, "echo '"+clean+"'")
	c.Flags = map[string]string{"force": "true"}
	if err := os.WriteFile("out", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := handle(t.Context(), c); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	if b, err := os.ReadFile("out"); err != nil || string(b) != clean+"\n" {
		t.Fatal(string(b), err)
	}
	if err := os.Mkdir("folder", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("out", "link"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"folder", "link"} {
		c.Args = []string{"-input", target}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, ".")
	}
}

func TestLateWriter(t *testing.T) {
	c := fixture(t)
	fake(t, "echo competitor >out; echo '"+clean+"'")
	c.Flags = map[string]string{"force": "true"}
	if err := os.WriteFile("out", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := handle(t.Context(), c)
	b, err := os.ReadFile("out")
	if err != nil || string(b) != "competitor\n" || len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatal(string(b), out, err)
	}
}

func TestCutReplay(t *testing.T) {
	c := fixture(t)
	fake(t, "exit 1")
	if err := os.WriteFile("cut.json", []byte(clean[:len(clean)-2]), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path, c.Args = "rmlint replay", []string{"cut.json", ".", "out"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, ".")
}

func TestUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	c := fixture(t)
	fake(t, "echo '"+clean+"'")
	for _, dir := range []string{"in/closed", "in/.hidden", "shut"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"in/a", "in/secret", "in/.hidden/b"} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"in/secret", "in/.hidden/b", "in/closed", "shut"} {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(path, 0o700) }()
	}
	for mode, want := range map[string]struct {
		count int
		first string
	}{"duplicates": {2, "in/closed"}, "empty": {1, "in/closed"}} {
		var text bytes.Buffer
		c.Path, c.Args = "rmlint "+mode, []string{"in", mode}
		c.JSON, c.Stdout = false, &text
		out := handle(t.Context(), c)
		data, _ := out.Data.(map[string]any)
		first, _ := data["first_unreadable"].(string)
		if len(out.Errors) != 0 || data["unreadable"] != want.count || !strings.HasSuffix(first, filepath.FromSlash(want.first)) || !strings.Contains(text.String(), "could not be read") {
			t.Errorf("%s: %v %s", mode, out, text.String())
		}
	}
	c.JSON = true
	c.Path, c.Args = "rmlint duplicates", []string{"shut", "out"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "in/a")
}
