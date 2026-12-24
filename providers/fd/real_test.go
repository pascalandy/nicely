package fd

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestRealTool runs the installed fd on local fixtures. It covers what the live
// plan cannot hold: dotfiles, ignore files, links, folders, and commands.
func TestRealTool(t *testing.T) {
	if _, err := exec.LookPath("fd"); err != nil {
		t.Skip("fd is not installed")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "none"))
	for _, name := range []string{"one.txt", "sub/deep/two.txt", ".hidden.txt", "ignored.txt", "-dash.txt", "new\nline.txt"} {
		write(t, name, "12345")
	}
	write(t, ".ignore", "ignored.txt\n")
	if err := os.Symlink("sub", "link"); err != nil {
		t.Fatal(err)
	}
	usual := []string{"./-dash.txt", "./new\nline.txt", "./one.txt", "./sub/deep/two.txt"}
	call := func(path string, flags map[string]string, args ...string) provider.Call {
		return provider.Call{Path: path, Args: args, Flags: flags, Printer: testPrinter(t), JSON: true}
	}
	for _, tc := range []struct {
		name  string
		flags map[string]string
		args  []string
		want  []string
	}{
		{"defaults", nil, []string{"txt"}, usual},
		{"hidden", map[string]string{"hidden": "true"}, []string{"hidden"}, []string{"./.hidden.txt"}},
		{"not hidden", nil, []string{"hidden"}, []string{}},
		{"no-ignore", map[string]string{"no-ignore": "true"}, []string{"ignored"}, []string{"./ignored.txt"}},
		{"ignored", nil, []string{"ignored"}, []string{}},
		{"follow", map[string]string{"follow": "true"}, []string{"two"}, []string{"./link/deep/two.txt", "./sub/deep/two.txt"}},
		{"max-depth", map[string]string{"max-depth": "1"}, []string{"two"}, []string{}},
		{"leading dash", nil, []string{"-dash"}, []string{"./-dash.txt"}},
		{"link then dots", nil, []string{"one", "link/.."}, []string{"link/../one.txt"}},
		{"folder", nil, []string{"deep", "sub"}, []string{"sub/deep/"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := data(t, run(call("fd find", tc.flags, tc.args...)))["matches"]; !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("dashed folder", func(t *testing.T) {
		write(t, "-dir/three.md", "")
		if got := data(t, run(call("fd find", nil, "three", "-dir")))["count"]; got != 1 {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("list link", func(t *testing.T) {
		got := data(t, run(call("fd list", nil, "^(link|one)")))
		if got["count"] != 2 || got["total_size_bytes"] != int64(5) {
			t.Fatalf("got %+v", got)
		}
	})
	// Each command prints the path that it got. The names hold a dash and a newline.
	t.Run("exec", func(t *testing.T) {
		c := call("fd exec", map[string]string{"pattern": "txt"}, "sh", "-c", `printf %s "$1"; case $1 in *one*) exit 3;; esac`, "_", "{}")
		plan := c
		plan.Flags = map[string]string{"pattern": "txt", "dry-run": "true"}
		if got := data(t, run(plan))["matches"]; !reflect.DeepEqual(got, usual) {
			t.Fatalf("got %q", got)
		}
		out := run(c)
		if len(out.Results) != len(usual) || registry(t).Decide(out).Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", out)
		}
		for i, item := range out.Results {
			got := item.Data.(fields)
			if got["path"] != usual[i] || got["stdout"] != usual[i] || (len(item.Errors) == 1) != (usual[i] == "./one.txt") {
				t.Fatalf("got %+v", item)
			}
		}
	})
	t.Run("exec-batch", func(t *testing.T) {
		c := call("fd exec-batch", map[string]string{"pattern": "txt"}, "sh", "-c", `printf %s $#`, "_")
		if got := data(t, run(c)); got["stdout"] != "4" || got["ran"] != true {
			t.Fatalf("got %+v", got)
		}
		c.Flags = map[string]string{"pattern": "nothing"}
		if got := data(t, run(c)); got["ran"] != false {
			t.Fatalf("got %+v", got)
		}
		c.Args = []string{"false"}
		if out := run(c); len(out.Errors) != 0 {
			t.Fatalf("got %+v", out)
		}
	})
	t.Run("dry run writes nothing", func(t *testing.T) {
		for _, path := range []string{"fd exec", "fd exec-batch"} {
			data(t, run(call(path, map[string]string{"dry-run": "true"}, "touch", "made")))
		}
		if _, err := os.Lstat("made"); !os.IsNotExist(err) {
			t.Fatalf("the dry run ran the command: %v", err)
		}
	})
}
