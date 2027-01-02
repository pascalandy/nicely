package buku

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	p := printer(t)
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"buku"}, args...))
	return root.Execute()
}

func assertManifestUsageInvalid(t *testing.T, args ...string) string {
	t.Helper()
	err := executeManifestCLI(t, args...)
	var fail *command.Failure
	if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
		t.Fatalf("%v: expected single command failure, got %v", args, err)
	}
	got := fail.Outcome.Errors[0]
	if got.Code != contract.UsageInvalid {
		t.Fatalf("%v: got code %s (%q), want %s", args, got.Code, got.Message, contract.UsageInvalid)
	}
	return got.Message
}

func TestLimitBoundsUsageInvalid(t *testing.T) {
	cmds := [][]string{
		{"list"},
		{"search", "pasta"},
		{"tagged", "cooking"},
	}
	for _, base := range cmds {
		zeroMsg := assertManifestUsageInvalid(t, append(append([]string{}, base...), "--limit", "0")...)
		negMsg := assertManifestUsageInvalid(t, append(append([]string{}, base...), "--limit", "-1")...)
		typeMsg := assertManifestUsageInvalid(t, append(append([]string{}, base...), "--limit", "abc")...)
		if zeroMsg == typeMsg || negMsg == typeMsg {
			t.Fatalf("%v: expected distinct range vs type messages, got %q / %q / %q", base, zeroMsg, negMsg, typeMsg)
		}
		if err := executeManifestCLI(t, append(append([]string{}, base...), "--limit", "1")...); err != nil {
			t.Fatalf("%v --limit 1 failed: %v", base, err)
		}
	}
}

func TestUpdateClearTagsFlagGroups(t *testing.T) {
	for _, tag := range []string{"--tag", "--add-tag", "--remove-tag"} {
		for _, clear := range []string{"--clear-tags", "--clear-tags=false"} {
			assertManifestUsageInvalid(t, "update", "1", clear, tag, "x")
		}
	}
	for _, edit := range [][]string{
		{"--title", "X"},
		{"--note", "X"},
		{"--url", "https://example.com/x", "--title", "X"},
	} {
		for _, switches := range [][]string{
			{"--clear-tags=false"},
			{"--clear-tags", "--clear-tags=false"},
			{"--clear-tags=false", "--clear-tags"},
		} {
			// The handler checks active conflicts after the last switch wins.
			args := append([]string{"update", "1"}, switches...)
			if err := executeManifestCLI(t, append(args, edit...)...); err != nil {
				t.Errorf("%v %v: %v", switches, edit, err)
			}
		}
	}
	if err := executeManifestCLI(t, "update", "1", "--clear-tags"); err != nil {
		t.Fatalf("standalone --clear-tags failed: %v", err)
	}
}

func TestTagsHumanAndJSONOutput(t *testing.T) {
	fakeTool(t, `case "$1" in -t) printf '     1. old (1)\n\n'; exit;; esac`, nil)
	dir := folder(t)
	for db, want := range map[string]string{
		"b.db":     "old (1)\nTags shown: 1.\n",
		"empty.db": "Tags shown: 0.\n",
	} {
		var human bytes.Buffer
		call := request(t, dir, "tag list", nil, flags{"database": "$D/" + db})
		call.JSON, call.Stdout = false, &human
		if v, _ := run(t, call); v.Exit != 0 {
			t.Fatalf("%s human: %+v", db, v)
		}
		if human.String() != want {
			t.Errorf("%s human stdout = %q, want %q", db, human.String(), want)
		}
		var jsonBuf bytes.Buffer
		jcall := request(t, dir, "tag list", nil, flags{"database": "$D/" + db})
		jcall.JSON, jcall.Stdout = true, &jsonBuf
		if v, _ := run(t, jcall); v.Exit != 0 {
			t.Fatalf("%s json: %+v", db, v)
		}
		if jsonBuf.Len() != 0 {
			t.Errorf("%s json mode wrote human stdout %q", db, jsonBuf.String())
		}
	}
}

func TestReorderDefaultDatabaseErrorPath(t *testing.T) {
	fakeTool(t, `case "$1 $2" in "-p --order") echo '[ERROR] database is locked' >&2; exit 1;; esac`, nil)
	dbDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dbPath := put(t, dbDir, "bookmarks.db", schema+"["+one+","+two+"]\n")
	t.Setenv("BUKU_DEFAULT_DBDIR", dbDir)
	call := request(t, dbDir, "reorder", nil, nil)
	delete(call.Flags, "database")
	out := Provider.Handlers["buku reorder"](t.Context(), call)
	if len(out.Errors) != 1 || out.Errors[0].Code != client.CodeDatabaseLocked {
		t.Fatalf("expected BUKU_DATABASE_LOCKED, got %+v", out.Errors)
	}
	if want := provider.Display(dbPath); !strings.Contains(out.Errors[0].Message, want) {
		t.Fatalf("expected resolved path %q in error message %q", want, out.Errors[0].Message)
	}
}

func TestClientEnvIsolation(t *testing.T) {
	check := `for v in BUKU_COLORS BUKU_CA_CERTS FIREFOX_PROFILE BUKU_DEFAULT_DBDIR BROWSER EDITOR TMUX_PANE STY; do
  eval "val=\${$v+set}"
  [ -z "$val" ] || { echo "leaked $v" >&2; exit 9; }
done
[ "$NO_COLOR" = "1" ] || { echo "NO_COLOR=$NO_COLOR" >&2; exit 9; }`
	fakeToolWithProbe(t, check, "", nil)
	dbDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dbPath := put(t, dbDir, "bookmarks.db", schema+"["+one+"]\n")
	for k, v := range map[string]string{
		"BUKU_DEFAULT_DBDIR": dbDir,
		"BUKU_COLORS":        "abcde",
		"BUKU_CA_CERTS":      "/tmp/fake-ca.pem",
		"FIREFOX_PROFILE":    "/tmp/ff-profile",
		"BROWSER":            "lynx",
		"EDITOR":             "vim",
		"TMUX_PANE":          "%1",
		"STY":                "1234.pts",
		"NO_COLOR":           "",
	} {
		t.Setenv(k, v)
	}
	call := request(t, dbDir, "list", nil, nil)
	delete(call.Flags, "database")
	v, data := run(t, call)
	if v.Exit != 0 || data["database"] != dbPath || data["count"] != 1 {
		t.Fatalf("env isolation list failed: verdict=%+v data=%+v", v, data)
	}
}
