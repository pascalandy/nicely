package organize

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPathEdgeCasesBothModes(t *testing.T) {
	const script = `case "$1" in
check)
  case "$2" in -*) exit 81 ;; esac
  echo 'No problems found in rules.yaml' ;;
run)
  if [ "$4" != "-W" ]; then exit 82; fi
  case "$5" in -*) exit 83 ;; esac
  printf '{"type":"START","simulate":false}\n{"type":"REPORT","success_count":0,"error_count":0}\n' ;;
esac`
	base, _, dir := setup(t, script)
	if err := os.MkdirAll(filepath.Join("sub", "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("sub", "target"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("-dashdir", 0o700); err != nil {
		t.Fatal(err)
	}
	const validYAML = "rules: [{locations: [.], actions: [{rename: new.txt}]}]\n"
	if err := os.WriteFile(filepath.Join("sub", "ok.yaml"), []byte(validYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-dash.yaml", []byte(validYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("sub", "deep"), "link"); err != nil {
		t.Fatal(err)
	}

	// Valid edge paths must succeed in both dry-run and non-dry-run modes.
	for _, tc := range []struct{ name, cfg, work string }{
		{"symlink-dotdot", "link/../ok.yaml", "link/../target"},
		{"leading-dash", "-dash.yaml", "-dashdir"},
	} {
		for _, dry := range []bool{true, false} {
			c := base
			c.Args = []string{tc.cfg, tc.work}
			c.Flags = map[string]string{"force": "true"}
			if dry {
				c.Flags = map[string]string{"dry-run": "true"}
			}
			if out := handle(t.Context(), c); len(out.Errors) != 0 {
				t.Fatalf("%s dry=%v: %+v", tc.name, dry, out.Errors)
			}
		}
	}

	// Missing parent + ".." and symlink + ".." pointing to absent entries refuse in both modes.
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, args := range [][]string{
		{"missing/../rules.yaml", "inbox"},
		{"rules.yaml", "missing/../inbox"},
		{"link/../rules.yaml", "inbox"},
		{"rules.yaml", "link/../inbox"},
	} {
		c := base
		c.Args = args
		providertest.Refuses(t, Provider, c, want, dir)
	}
}

func TestAdversarialInputs(t *testing.T) {
	c, _, dir := setup(t, "exit 9")
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}

	// Unsafe actions.
	for _, action := range []string{
		"delete", "trash", "{shell: false}", "{python: false}",
		"{rename: {name: a, on_conflict: overwrite}}", "{rename: '../escape'}", "{rename: '{name}.txt'}",
	} {
		if err := os.WriteFile("rules.yaml", []byte("rules: [{locations: [.], actions: ["+action+"]}]"), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}

	// Malformed, multi-doc, unknown keys, anchors, and aliases.
	c.Flags = map[string]string{"force": "true"}
	for _, badYAML := range []string{
		"rules: [", "rules: []", "rules: [{locations: [.], actions: []}]", "rules: []\n---\nrules: []",
		"rules: [{locations: [.], actions: [{rename: x}]}]\n---\nother: yes",
		"rules: [{locations: [.], actions: [{rename: x}], unknown: 3}]",
		"base: &a [.]\nrules: [{locations: *a, actions: [{rename: x}]}]",
		"rules: &r [{locations: [.], actions: [{rename: x}]}]",
		"rules: [{locations: [&loc .], actions: [{rename: x}]}]",
		"rules: [{locations: [/tmp], actions: [{rename: x}]}]",
		"rules: [{locations: [..], actions: [{rename: x}]}]",
		"rules: [{locations: [.], filters: [{name: foo}], actions: [{rename: x}]}]",
		"rules: [{locations: [.], actions: [{rename: a/b}]}]",
		"rules: [{locations: [.], actions: [{move: .}]}]",
		"rules: [{locations: [.], actions: [{copy: dest/}]}]",
		"rules: [{locations: [.], actions: [{copy: x.txt}, {move: b.txt}]}]",
	} {
		if err := os.WriteFile("rules.yaml", []byte(badYAML), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}

	// Oversized config (>1 MiB), directory config, and FIFO config.
	big := append([]byte("rules: [{locations: [.], actions: [{rename: new.txt}]}]\n# "), bytes.Repeat([]byte("a"), 1<<20)...)
	if err := os.WriteFile("big.yaml", big, 0o600); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(t.TempDir(), "pipe.yaml")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []string{"big.yaml", "inbox", fifo} {
		c.Args = []string{cfg, "inbox"}
		providertest.Refuses(t, Provider, c, want, dir)
	}

	// Bad directory and whitespace-padded or invalid tags.
	if err := os.WriteFile("rules.yaml", []byte("rules: [{locations: [.], actions: [{rename: new.txt}]}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"missing", "rules.yaml"} {
		c.Args = []string{"rules.yaml", folder}
		providertest.Refuses(t, Provider, c, want, dir)
	}
	c.Args = []string{"rules.yaml", "inbox"}
	for _, tags := range []string{"", "-blue", "red,*", "bad!", " red", "red ", "red, blue", " "} {
		c.Flags = map[string]string{"tags": tags}
		providertest.Refuses(t, Provider, c, want, dir)
	}
}

func TestSymlinkEscapeRefused(t *testing.T) {
	base, registry, _ := setup(t, "exit 9")
	if err := os.Mkdir("outside", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("outside", "keep.txt"), []byte("outside-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "outside"), filepath.Join("inbox", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join("inbox", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "outside"), filepath.Join("inbox", "sub", "link")); err != nil {
		t.Fatal(err)
	}

	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	cases := []struct{ name, yaml string }{
		{"move", "rules: [{locations: [.], actions: [{move: link/out.txt}]}]\n"},
		{"copy", "rules: [{locations: [.], actions: [{copy: link/out.txt}]}]\n"},
		{"location", "rules: [{locations: [link], actions: [{rename: out.txt}]}]\n"},
		{"rename", "rules: [{locations: [.], actions: [{rename: link}]}]\n"},
		{"nested-move", "rules: [{locations: [.], actions: [{move: sub/link/out.txt}]}]\n"},
		{"move-then-rename", "rules: [{locations: [.], actions: [{move: sub/b.txt}, {rename: link}]}]\n"},
	}
	modes := []struct {
		label string
		path  string
		flags map[string]string
	}{
		{"run-dry", "organize run", map[string]string{"dry-run": "true"}},
		{"run-force", "organize run", map[string]string{"force": "true"}},
		{"sim", "organize sim", map[string]string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile("rules.yaml", []byte(tc.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, m := range modes {
				for _, jsonMode := range []bool{true, false} {
					c := base
					c.Path, c.Flags, c.JSON = m.path, m.flags, jsonMode
					var buf bytes.Buffer
					c.Stdout = &buf
					if got := verdict(registry, handle(t.Context(), c)); got != want {
						t.Fatalf("%s json=%v: got %+v, want %+v", m.label, jsonMode, got, want)
					}
					if buf.Len() != 0 {
						t.Fatalf("%s json=%v: unexpected stdout %q", m.label, jsonMode, buf.String())
					}
					assertUnchanged(t, filepath.Join("inbox", "a.txt"), "alpha")
					assertUnchanged(t, filepath.Join("outside", "keep.txt"), "outside-data")
					if _, err := os.Stat(filepath.Join("outside", "out.txt")); !os.IsNotExist(err) {
						t.Fatalf("%s: outside/out.txt created", m.label)
					}
				}
			}
		})
	}
}
