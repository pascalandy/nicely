package f2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/f2/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func checked(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestInvalidGeneratedNames(t *testing.T) {
	for _, op := range []string{"preview", "rename", "directories", "pair", "move", "resolve"} {
		t.Run(op, func(t *testing.T) {
			call, _, dir := setup(t, "exit 3")
			call.Path = "f2 " + op
			checked(t, os.Mkdir("dest", 0o700))
			for _, repl := range []string{"", ".", "..", "$9"} {
				call.Args = []string{".", "^(A B|dest)$", repl}
				if op == "move" {
					call.Args = append(call.Args, "dest")
				}
				if op == "preview" {
					out := handle(t.Context(), call)
					if len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
						t.Fatalf("preview: %+v", out)
					}
					continue
				}
				providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
			}
		})
	}
}

func TestProtectedMapping(t *testing.T) {
	for _, op := range []string{"csv", "undo"} {
		t.Run(op, func(t *testing.T) {
			call, _, dir := setup(t, "exit 3")
			checked(t, os.MkdirAll("sub/deep", 0o700))
			path := "sub/deep/input"
			content := "sub,other\n"
			if op == "undo" {
				content = `[{"from":"other","to":"sub","sha256":"` + strings.Repeat("0", 64) + `"}]`
			}
			checked(t, os.WriteFile(path, []byte(content), 0o600))
			checked(t, os.Mkdir("other", 0o700))
			call.Path, call.Args = "f2 "+op, []string{path}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
		})
	}
}

func TestDashDestination(t *testing.T) {
	for _, op := range []string{"move", "clean"} {
		t.Run(op, func(t *testing.T) {
			script := `echo '[{"status":"ok","source":"old","target":"new","base_dir":"-src","target_dir":"./-dest","is_dir":false}]'`
			if op == "clean" {
				script = `[ "$4" = "./-dest" ] && [ "$6" = "^(old)$" ] || exit 3
echo '[{"status":"ok","source":"old","target":"old","base_dir":"-src","target_dir":"./-dest","is_dir":true}]'`
			}
			call, _, _ := setup(t, script)
			call.Path = "f2 " + op
			checked(t, os.Mkdir("-src", 0o700))
			checked(t, os.Mkdir("-dest", 0o700))
			alias := filepath.Join(t.TempDir(), "alias")
			checked(t, os.Link("A B", alias))
			to := "-dest/new"
			if op == "clean" {
				to = "-dest/old"
				call.Args = []string{"-src", "-dest"}
				checked(t, os.Mkdir("-src/old", 0o700))
				checked(t, os.Mkdir("-src/busy", 0o700))
				checked(t, os.Mkdir("-dest/busy", 0o700))
				checked(t, os.Symlink(alias, "-src/busy/link"))
			} else {
				call.Args = []string{"-src", "old", "new", "-dest"}
				checked(t, os.Link(alias, "-src/old"))
			}
			before, err := os.Stat("-src/old")
			checked(t, err)
			for _, dry := range []string{"true", "false"} {
				call.Flags["dry-run"] = dry
				changes, bad := client.Run(t.Context(), call, manifest)
				if bad != nil || len(changes) != 1 || changes[0].To != to {
					t.Fatalf("changes %+v, error %+v", changes, bad)
				}
				path := to
				if dry == "true" {
					path = "-src/old"
					if _, err := os.Lstat(to); !os.IsNotExist(err) {
						t.Fatal("dry run published target")
					}
				}
				after, err := os.Stat(path)
				checked(t, err)
				if !os.SameFile(before, after) {
					t.Fatal("changed identity")
				}
				data, err := os.ReadFile(alias)
				checked(t, err)
				if string(data) != "alpha\n" {
					t.Fatal("changed alias")
				}
			}
		})
	}
}
