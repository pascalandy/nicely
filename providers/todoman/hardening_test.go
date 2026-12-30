package todoman

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const doneScript = `file=${2%/*}/lists/A/a.ics
case "$6" in
 list)
  case "$(cat_stub=0; while IFS= read -r l; do [ "$l" = "STATUS:COMPLETED" ] && cat_stub=1; done < "$file"; echo "$cat_stub")" in
   1) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":true,"recurring":false,"priority":0}]' ;;
   *) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]' ;;
  esac ;;
 path) echo "$file" ;;
 done) printf 'BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:a\nSUMMARY:Tea\nSTATUS:COMPLETED\nEND:VTODO\nEND:VCALENDAR\n' > "$file" ;;
 *) exit 1 ;;
esac`

func TestStderrMapping(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "todoman")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("exit0-unmatched-stderr", func(t *testing.T) {
		c := fixture(t, "echo 'warning: odd' >&2\necho '[]'\nexit 0", "")
		out := handle(t.Context(), c, "done")
		if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("got %+v", v)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatalf("unexpected output: %v", err)
		}
	})
	t.Run("exit0-failed-to-read-entry", func(t *testing.T) {
		c := fixture(t, "echo 'Failed to read entry /tmp/lists/A/a.ics.' >&2\necho '[]'\nexit 0", "")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, c.Args[0])
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatalf("unexpected output: %v", err)
		}
		c.Path = "todoman list"
		c.Args = c.Args[:1]
		out := handle(t.Context(), c, "list")
		if v := m.Registry().Decide(out); v.Lead != contract.UsageInvalid || v.Exit != 2 {
			t.Fatalf("list got %+v", v)
		}
	})
	t.Run("post-mutation-stderr-stays-runtime", func(t *testing.T) {
		script := `file=${2%/*}/lists/A/a.ics
case "$6" in
 list) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]' ;;
 path) echo "$file" ;;
 done) echo 'Failed to read entry /tmp/lists/A/a.ics.' >&2; exit 0 ;;
 *) exit 1 ;;
esac`
		c := fixture(t, script, "")
		out := handle(t.Context(), c, "done")
		if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("post-mutation got %+v", v)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatalf("unexpected output: %v", err)
		}
	})
	t.Run("truncated-path-stdout", func(t *testing.T) {
		script := `case "$6" in
 list) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]' ;;
 path) printf '%s' "${2%/*}/lists/A/" ;;
 *) exit 1 ;;
esac`
		c := fixture(t, script, "")
		out := handle(t.Context(), c, "done")
		if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("truncated path got %+v", v)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatalf("unexpected output: %v", err)
		}
	})
}

func TestUmask077Publication(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	c := fixture(t, doneScript, "")
	if err := os.Chmod(c.Args[0]+"/A", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(c.Args[0]+"/A/a.ics", 0o644); err != nil {
		t.Fatal(err)
	}
	if out := handle(t.Context(), c, "done"); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	err := filepath.WalkDir(c.Args[1], func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has group/other bits: %#o", path, info.Mode().Perm())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProviderPaths(t *testing.T) {
	t.Run("symlink-dotdot-and-leading-dash", func(t *testing.T) {
		c := fixture(t, doneScript, "")
		base := filepath.Dir(c.Args[0])
		if err := os.Rename(c.Args[0], base+"/-tasks"); err != nil {
			t.Fatal(err)
		}
		c.Args[0] = base + "/-tasks"
		c.Args[1] = base + "/-out"
		c.Flags = map[string]string{"dry-run": "true"}
		if out := handle(t.Context(), c, "done"); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
		c.Flags = nil
		if out := handle(t.Context(), c, "done"); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		if _, err := os.Stat(c.Args[1] + "/A/a.ics"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(base+"/-tasks", base+"/link"); err != nil {
			t.Fatal(err)
		}
		c.Args[1] = base + "/link/../via-link"
		c.Flags = map[string]string{"dry-run": "true"}
		if out := handle(t.Context(), c, "done"); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		c.Flags = nil
		if out := handle(t.Context(), c, "done"); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		if _, err := os.Stat(base + "/via-link/A/a.ics"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("missing-parent-dotdot-refused", func(t *testing.T) {
		c := fixture(t, doneScript, "")
		base := filepath.Dir(c.Args[0])
		c.Args[1] = base + "/missing/../out"
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, c.Args[0])
		c.Args[0] = base + "/missing/../tasks"
		c.Args[1] = base + "/out"
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, base+"/tasks")
	})
}

func TestPriorityManifestBounds(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "todoman")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"todoman new", "todoman edit"} {
		cmd, ok := m.Command(path)
		if !ok {
			t.Fatalf("missing %s", path)
		}
		var arg contract.Arg
		for _, a := range cmd.Args {
			if a.Name == "priority" {
				arg = a
				break
			}
		}
		if arg.ArgType() != contract.TypeInteger || arg.Minimum != int64(0) || arg.Maximum != int64(9) {
			t.Fatalf("%s priority bounds: %+v", path, arg)
		}
		for _, okVal := range []string{"0", "1", "5", "9"} {
			if !arg.Accepts(okVal) {
				t.Fatalf("%s rejected %q", path, okVal)
			}
		}
		for _, badVal := range []string{"-1", "10", "x"} {
			if arg.Accepts(badVal) {
				t.Fatalf("%s accepted %q", path, badVal)
			}
		}
	}
}
