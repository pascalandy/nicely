package organize

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestStderrOnExitZeroAllVerbs(t *testing.T) {
	const script = `case "$1" in
check)
  if [ "$FAIL_VERB" = check ]; then echo 'No problems found in rules.yaml'; echo 'warn' >&2; exit 0; fi
  echo 'No problems found in rules.yaml' ;;
show) printf 'rules:\n    - locations:\n        - .\n      actions:\n        - copy: dest.txt\n'; echo 'warn' >&2 ;;
list) printf '┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n┡━━━━━━━━╇━━━━━━┩\n└────────┴──────┘\n'; echo 'warn' >&2 ;;
sim) printf '{"type":"START","simulate":true}\n{"type":"REPORT","success_count":0,"error_count":0}\n'; echo 'warn' >&2 ;;
run) printf '{"type":"START","simulate":false}\n{"type":"REPORT","success_count":0,"error_count":0}\n'; echo 'warn' >&2 ;;
esac`
	base, registry, _ := setup(t, script)
	if err := os.WriteFile("rules.yaml", []byte("rules: [{locations: [.], actions: [{copy: dest.txt}]}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		verb, path string
		args       []string
		flags      map[string]string
	}{
		{"check", "organize check", []string{"rules.yaml"}, map[string]string{}},
		{"show", "organize show", []string{"rules.yaml"}, map[string]string{}},
		{"list", "organize list", nil, map[string]string{}},
		{"sim", "organize sim", []string{"rules.yaml", "inbox"}, map[string]string{}},
		{"run", "organize run", []string{"rules.yaml", "inbox"}, map[string]string{"force": "true"}},
	} {
		t.Setenv("FAIL_VERB", tc.verb)
		c := base
		c.Path, c.Args, c.Flags = tc.path, tc.args, tc.flags
		if got := verdict(registry, handle(t.Context(), c)); got != want {
			t.Fatalf("%s: got %+v, want %+v", tc.verb, got, want)
		}
		assertUnchanged(t, "inbox/a.txt", "alpha")
		if _, err := os.Stat("inbox/dest.txt"); !os.IsNotExist(err) {
			t.Fatalf("%s: published dest.txt on stderr failure", tc.verb)
		}
		assertNoStagingDir(t, "inbox")
	}
}

func TestTruncatedOutputOnExitZeroAllVerbs(t *testing.T) {
	const script = `case "$1" in
check)
  if [ "$FAIL_VERB" = check ]; then echo 'truncated'; exit 0; fi
  echo 'No problems found in rules.yaml' ;;
show) echo 'rules:' ;;
list) printf '┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n' ;;
sim) echo '{"type":"START","simulate":true}' ;;
run) echo '{"type":"START","simulate":false}' ;;
esac`
	base, registry, _ := setup(t, script)
	if err := os.WriteFile("rules.yaml", []byte("rules: [{locations: [.], actions: [{copy: dest.txt}]}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		verb, path string
		args       []string
		flags      map[string]string
	}{
		{"check", "organize check", []string{"rules.yaml"}, map[string]string{}},
		{"show", "organize show", []string{"rules.yaml"}, map[string]string{}},
		{"list", "organize list", nil, map[string]string{}},
		{"sim", "organize sim", []string{"rules.yaml", "inbox"}, map[string]string{}},
		{"run", "organize run", []string{"rules.yaml", "inbox"}, map[string]string{"force": "true"}},
	} {
		t.Setenv("FAIL_VERB", tc.verb)
		c := base
		c.Path, c.Args, c.Flags = tc.path, tc.args, tc.flags
		if got := verdict(registry, handle(t.Context(), c)); got != want {
			t.Fatalf("%s: got %+v, want %+v", tc.verb, got, want)
		}
		assertUnchanged(t, "inbox/a.txt", "alpha")
		if _, err := os.Stat("inbox/dest.txt"); !os.IsNotExist(err) {
			t.Fatalf("%s: published dest.txt on truncated output", tc.verb)
		}
		assertNoStagingDir(t, "inbox")
	}
}

func TestEnvStripping(t *testing.T) {
	const script = `if [ -n "$FORCE_COLOR$CLICOLOR_FORCE$ORGANIZE_CONFIG$ORGANIZE_EXIFTOOL_PATH$ORGANIZE_NORMALIZE_UNICODE$EDITOR" ]; then exit 91; fi
if [ "$COLUMNS" != 4096 ] || [ "$NO_COLOR" != 1 ]; then exit 92; fi
if [ "$XDG_CONFIG_HOME" != /tmp/xdg-keep ]; then exit 93; fi
case "$1" in
check) echo 'No problems found in rules.yaml' ;;
list) printf '┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n┡━━━━━━━━╇━━━━━━┩\n└────────┴──────┘\n' ;;
run) printf '{"type":"START","simulate":false}\n{"type":"REPORT","success_count":0,"error_count":0}\n' ;;
esac`
	base, _, _ := setup(t, script)
	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("ORGANIZE_CONFIG", "/bad")
	t.Setenv("ORGANIZE_EXIFTOOL_PATH", "/bad")
	t.Setenv("ORGANIZE_NORMALIZE_UNICODE", "0")
	t.Setenv("EDITOR", "vi")
	t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-keep")

	for _, tc := range []struct {
		path  string
		args  []string
		flags map[string]string
	}{
		{"organize list", nil, map[string]string{}},
		{"organize check", []string{"rules.yaml"}, map[string]string{}},
		{"organize run", []string{"rules.yaml", "inbox"}, map[string]string{"force": "true"}},
	} {
		c := base
		c.Path, c.Args, c.Flags = tc.path, tc.args, tc.flags
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatalf("%s failed env check: %+v", tc.path, out.Errors)
		}
	}
}

func TestListMissingFooterOnly(t *testing.T) {
	const script = `if [ "$1" = list ]; then
  printf '┏━━━━━━━━┳━━━━━━┓\n┃ Config ┃ Path ┃\n┡━━━━━━━━╇━━━━━━┩\n│ alpha  │ /tmp/a.yaml │\n│ beta   │ /tmp/b.yaml │\n'
  exit 0
fi
exit 9`
	c, registry, _ := setup(t, script)
	c.Path, c.Args, c.Flags = "organize list", nil, map[string]string{}
	want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	if got := verdict(registry, handle(t.Context(), c)); got != want {
		t.Fatalf("list missing footer: got %+v, want %+v", got, want)
	}
}

func assertNoStagingDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ncly-organize-") {
			t.Fatalf("leaked staging directory %s in %s", e.Name(), dir)
		}
	}
}
