package pandoc

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestPublishRace(t *testing.T) {
	for _, tc := range []struct{ name, force, initial string }{
		{"create", "", ""}, {"force-create", "true", ""}, {"replace", "true", "before"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("input", []byte("source"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.initial != "" {
				if err := os.WriteFile("out", []byte(tc.initial), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c, r := setup(t, "echo competing > out; echo result")
			c.Path = "pandoc export"
			c.Args = []string{"input"}
			c.Flags = map[string]string{"output": "out", "force": tc.force}
			if v := r.Decide(write(t.Context(), c)); v.Lead != "PANDOC_OUTPUT_CONFLICT" {
				t.Fatal(v)
			}
			b, err := os.ReadFile("out")
			if err != nil || string(b) != "competing\n" {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestWriteChecks(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("input", []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("input", "alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("input", "link"); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{"-", "alias", "link", "missing/../file", "input", "out"} {
		for _, dry := range []string{"true", "false"} {
			c, r := setup(t, "")
			c.Path = "pandoc export"
			c.Args = []string{"input"}
			c.Flags = map[string]string{"output": dest, "force": "true", "dry-run": dry}
			want := contract.UsageInvalid
			if dest == "out" {
				want = contract.PrereqMissing
			}
			if v := r.Decide(write(t.Context(), c)); v.Lead != want {
				t.Fatal(dest, v)
			}
		}
	}
}
