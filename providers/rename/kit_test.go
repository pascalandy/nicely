package rename

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake stands for perl-rename. It takes the new names from FAKE_SED instead of the expression,
// and FAKE selects a fault.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo "perl-rename 1.16.3"; exit 0; fi
plan= mode=mv backup= suffix= arrow="->"
while [ "$1" != -- ]; do
  case "$1" in
  -n) plan=1 ;; -c) mode=cp ;; -l) mode=ln arrow="=>" ;; -b) backup=1 ;; -V) shift ;; --suffix=*) suffix="${1#--suffix=}" ;;
  esac
  shift
done
shift 2
[ -z "$FAKE_ENV" ] || env > "$FAKE_ENV"
case "$FAKE" in
message) echo "$FAKE_TEXT" >&2; exit 2 ;;
garbage) echo "something new"; exit 0 ;;
bad-backup) echo "backup: z -> y"; echo "$1 -> x"; exit 0 ;;
lone-backup) echo "backup: x -> y"; exit 0 ;;
esac
if [ -z "$plan" ]; then
  case "$FAKE" in
  silent) exit 0 ;;
  stderr) echo "perl-rename: cannot create" >&2; exit 0 ;;
  hang) : > "$FAKE_TEXT"; sleep 60 ;;
  race) printf other > "$FAKE_TEXT" ;;
  swap) printf other > "$FAKE_TEXT.new"; mv "$FAKE_TEXT.new" "$FAKE_TEXT" ;;
  esac
fi
for f; do
  new=${f%/*}/$(printf '%s' "${f##*/}" | sed "$FAKE_SED")
  [ "$new" != "$f" ] || continue
  if [ -n "$backup" ] && [ -e "$new" ]; then
    n=1
    while [ -e "$new.~$n~" ]; do n=$((n + 1)); done
    old="$new${suffix:-.~$n~}"
    # The real tool counts from the highest number.
    for b in "$new".~*~; do
      [ -n "$suffix" ] || [ ! -e "$b" ] || { h="${b#"$new".\~}"; old="$new.~$((${h%\~} + 1))~"; }
    done
    if [ -n "$plan" ]; then echo "backup: $new -> $old"; else mv "$new" "$old"; fi
  fi
  case "$new" in */*) [ -z "$plan" ] || [ -d "${new%/*}" ] || echo "mkdir: ${new%/*}" ;; esac
  echo "$f $arrow $new"
  [ -n "$plan" ] && continue
  if [ "$mode" = cp ] && [ "$FAKE" = truncate ]; then printf x > "$new"; else $mode "$f" "$new"; fi
done
`

func useFake(t *testing.T, fault, text string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "perl-rename"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE", fault)
	t.Setenv("FAKE_TEXT", text)
	t.Setenv("FAKE_ENV", "")
	names(t, `s/\.jpeg$/.jpg/`)
}

func names(t *testing.T, sed string) { t.Helper(); t.Setenv("FAKE_SED", sed) }

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// inFolder starts the test in a new folder with the given files.
func inFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type flags = map[string]string

// jpg is the rule of most tests. The fake follows FAKE_SED, and the real tool follows this rule.
func jpg(more ...string) flags {
	f := flags{"find": ".jpeg", "replace": ".jpg"}
	for _, name := range more {
		f[name] = "true"
	}
	return f
}

func newCall(t *testing.T, verb string, f flags, files ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "rename " + verb, Args: files, Flags: f, JSON: true, Mode: contract.NonInteractive, Printer: printer(t)}
}

func run(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	return Provider.Handlers[call.Path](t.Context(), call)
}

// done runs a command that must succeed and gives its data.
func done(t *testing.T, verb string, f flags, files ...string) map[string]any {
	t.Helper()
	out := run(t, newCall(t, verb, f, files...))
	if len(out.Errors) != 0 {
		t.Fatalf("%s %v %q: %+v", verb, f, files, out.Errors)
	}
	return out.Data.(map[string]any)
}

func wants(t *testing.T, got, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %v, want %v", key, got[key], value)
		}
	}
}

func refuses(t *testing.T, call provider.Call, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	out := run(t, call)
	if got := registry(t).Decide(out); got != (contract.Verdict{Lead: code, Exit: exit}) {
		t.Errorf("%s %q: %+v %+v, want %s", call.Path, call.Args, got, out.Errors, code)
	}
}

// holds checks every file of the current folder, so a lost or a leftover file fails.
func holds(t *testing.T, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			if len(e.Name()) > 6 && e.Name()[:6] == ".ncly-" {
				t.Errorf("private folder stays: %s", e.Name())
			}
			continue
		}
		data, err := os.ReadFile(e.Name())
		if content, known := want[e.Name()]; err != nil || !known || string(data) != content {
			t.Errorf("%q holds %q (%v), want %q", e.Name(), data, err, content)
		}
	}
	for name := range want {
		if _, err := os.Lstat(name); err != nil {
			t.Errorf("missing: %v", err)
		}
	}
}
