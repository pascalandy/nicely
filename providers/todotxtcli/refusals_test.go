package todotxtcli

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestTaskRefusals(t *testing.T) {
	c := fixture(t, "exit 1")
	dir, out := c.Args[0], c.Args[1]
	c.Mode = contract.NonInteractive
	for name, text := range map[string]string{"todo.txt": "(A) One\nPlain\nx 2025-01-01 Paid\n\n", "inbox.txt": "Other\n"} {
		if err := os.WriteFile(dir+"/"+name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		verb string
		args []string
		code contract.Code
	}{
		{"delete", []string{"1"}, contract.ConfirmationRequired},
		{"remove-term", []string{"1", "One"}, contract.ConfirmationRequired},
		{"move", []string{"1", "inbox.txt"}, contract.ConfirmationRequired},
		{"remove-term", []string{"1", "absent"}, contract.UsageInvalid},
		{"complete", []string{"0"}, contract.UsageInvalid},
		{"complete", []string{"-1"}, contract.UsageInvalid},
		{"complete", []string{"hi"}, contract.UsageInvalid},
		{"complete", []string{"3"}, contract.UsageInvalid},
		{"complete", []string{"4"}, contract.UsageInvalid},
		{"complete", []string{"5"}, contract.UsageInvalid},
		{"prioritize", []string{"1", "a"}, contract.UsageInvalid},
		{"prioritize", []string{"1", "A"}, contract.UsageInvalid},
		{"deprioritize", []string{"2"}, contract.UsageInvalid},
		{"deduplicate", nil, contract.UsageInvalid},
		{"add-many", []string{"One\n\nTwo"}, contract.UsageInvalid},
		{"add-many", []string{"One\n \nTwo"}, contract.UsageInvalid},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			c.Path = "todotxtcli " + tc.verb
			c.Args = append([]string{dir, out}, tc.args...)
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: 2}, dir)
		})
	}
}

func TestInvalidLists(t *testing.T) {
	c := fixture(t, "exit 1")
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	c.Path = "todotxtcli list"
	for _, tc := range []struct{ name, text, term string }{
		{"", "", ""},
		{"1bad.txt", "One\n", ""},
		{"todo.txt", "\xff\n", ""},
		{"todo.txt", "One\r\n", ""},
		{"todo.txt", "One", ""},
		{"todo.txt", strings.Repeat("a", 512*1024) + "\n", ""},
		{"todo.txt", "One\n", "bad term"},
	} {
		dir := t.TempDir()
		if tc.name != "" {
			if err := os.WriteFile(dir+"/"+tc.name, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.name != "todo.txt" {
				if err := os.WriteFile(dir+"/todo.txt", nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		c.Args = []string{dir}
		if tc.term != "" {
			c.Flags = map[string]string{"term": tc.term}
		}
		if v := m.Registry().Decide(handle(t.Context(), c, "ls")); v.Lead != contract.UsageInvalid || v.Exit != 2 {
			t.Fatalf("%s: %+v", tc.name, v)
		}
	}
}

func TestAddManyFinalNewline(t *testing.T) {
	c := fixture(t, `for arg do last=$arg; done
printf '%s\n' "$last" >> "$HOME/todo.txt"`)
	c.Path = "todotxtcli add-many"
	c.Args[2] = "Tea\nMilk\n"
	c.Flags = map[string]string{"dry-run": "true"}
	if out := handle(t.Context(), c, "addm"); len(out.Errors) != 0 {
		t.Fatal(out.Errors)
	}
	c.Flags["dry-run"] = "false"
	if out := handle(t.Context(), c, "addm"); len(out.Errors) != 0 {
		t.Fatal(out.Errors)
	}
	data, err := os.ReadFile(c.Args[1] + "/todo.txt")
	if err != nil || string(data) != "One\nTea\nMilk\n" {
		t.Fatalf("%q %v", data, err)
	}
}
