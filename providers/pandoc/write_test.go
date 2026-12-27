package pandoc

import (
	"bytes"
	"os"
	"strings"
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

func TestPreparationParity(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"input", "occupied"} {
		if err := os.WriteFile(name, []byte("prior"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		op, from, to, dest string
		code               contract.Code
	}{
		{"export", "markdown", "html", "occupied", contract.ConfirmationRequired},
		{"export", "markdown", "bogus", "new", contract.UsageInvalid},
		{"export", "docx", "html", "new", contract.UsageInvalid},
		{"extract", "docx", "", "new", contract.UsageInvalid},
		{"export", "markdown", "json", "new", contract.Runtime},
	} {
		c, r := setup(t, `if [ "$3" = --to=bogus ]; then echo 'Unknown output format' >&2; exit 6; fi
echo invalid`)
		c.Path = "pandoc " + tc.op
		c.Args = []string{"input"}
		for _, json := range []bool{true, false} {
			c.JSON = json
			for _, dry := range []string{"true", "false"} {
				c.Flags = map[string]string{"from": tc.from, "to": tc.to, "output": tc.dest, "dry-run": dry}
				v := r.Decide(write(t.Context(), c))
				if v.Lead != tc.code || v.Exit != map[contract.Code]contract.ExitCode{contract.Runtime: 1, contract.UsageInvalid: 2, contract.ConfirmationRequired: 2}[tc.code] {
					t.Fatal(tc, json, dry, v)
				}
				if b, err := os.ReadFile("occupied"); err != nil || string(b) != "prior" {
					t.Fatal(string(b), err)
				}
				if _, err := os.Stat("new"); !os.IsNotExist(err) {
					t.Fatal("unexpected publication", err)
				}
			}
		}
	}
}

func TestSameSizeEditDuringRender(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"input", "out", "stamp"} {
		if err := os.WriteFile(name, []byte("before"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat("out")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes("stamp", info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	c, r := setup(t, "printf edited > out; /usr/bin/touch -r stamp out || exit 1; echo result")
	c.Path = "pandoc export"
	c.Args = []string{"input"}
	c.Flags = map[string]string{"output": "out", "force": "true"}
	v := r.Decide(write(t.Context(), c))
	b, err := os.ReadFile("out")
	if err != nil || string(b) != "edited" || v.Lead != "PANDOC_OUTPUT_CONFLICT" || v.Exit != 1 {
		t.Fatal(v, string(b), err)
	}
}

func TestInteractivePreviewNeverPrompts(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"input", "out"} {
		if err := os.WriteFile(name, []byte("prior"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, r := setup(t, "echo result")
	var buf bytes.Buffer
	answer := strings.NewReader("y\n")
	c.Path = "pandoc export"
	c.Mode = contract.Interactive
	c.JSON = false
	c.Stdin = answer
	c.Stdout = &buf
	c.Args = []string{"input"}
	c.Flags = map[string]string{"output": "out", "dry-run": "true"}
	v := r.Decide(write(t.Context(), c))
	if v.Lead != contract.ConfirmationRequired || v.Exit != 2 || buf.Len() != 0 || answer.Len() != 2 {
		t.Fatal(v, buf.String(), answer.Len())
	}
}
