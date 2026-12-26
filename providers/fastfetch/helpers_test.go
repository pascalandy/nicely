package fastfetch

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// lists answers the version probe and each list as fastfetch 2.72.0 does. Then each test adds its report.
const lists = `#!/bin/sh
if [ "$1" = "--version" ]; then echo "fastfetch 2.72.0 (x86_64)"; exit 0; fi
case "$3" in
--list-modules) printf 'Battery:Print battery\nBIOS:Print BIOS\nBreak:Print an empty line\nColors:Colors\nCommand:Run scripts\nCPU:Print CPU\nCustom:Print a text\nDisplay:Print screens\nMonitor:Same as Display\nOS:Print OS\nWeather:Print weather\n'; exit 0 ;;
--list-logos) printf 'Builtin logos:\n1)  "arch" "archmerge" \n2)  "arch_small" "arch_small" \n3)  "z/OS" \n\nCustom logos:\nmine.txt\n'; exit 0 ;;
--print-logos) printf 'arch:\n /\\\n\narch_small:\n ^\nz/OS:\n zz: \n'; exit 0 ;;
--list-presets) printf 'ci.jsonc\nexamples/2.jsonc\nlost.jsonc\n'; exit 0 ;;
--list-data-paths) printf '%s/\n/nope/\n%s/\n' "$DATA" "$DATA"; exit 0 ;;
--list-config-paths) printf '/a/\n/b/\n/a/\n'; exit 0 ;;
--list-features) printf 'drm\nLua 5.5\n'; exit 0 ;;
--print-structure) printf 'OS:CPU:Colors\n'; exit 0 ;;
--gen-config) [ -n "$BAD" ] && { printf '{"modules":["os"'; exit 0; }
  if [ "$5" = "--structure" ]; then printf '{"modules":["os","cpu"]}\n'; else printf '{"modules":["os","cpu","colors"]}\n'; fi; exit 0 ;;
esac
`

// fake installs a fastfetch that answers the lists, then runs script.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "fastfetch"), []byte(lists+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// found answers each named module as a fact, as a text report asks for it. The script then only draws.
const found = `if [ "$3" = "--json" ]; then
  [ "$4" = "--structure" ] || set -- "$1" "$2" "$3" "$4" OS
  IFS=:; for m in $5; do list="$list${list:+,}{\"type\":\"$m\",\"result\":\"x\"}"; done; echo "[$list]"; exit 0
fi
`

// says prints one answer for a report.
func says(answer string) string { return "/bin/cat <<'END'\n" + answer + "\nEND\n" }

func testPrinter(t *testing.T) *i18n.Printer {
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

// call makes a call of path with args, and with flags as pairs.
func call(path string, args []string, flags ...string) provider.Call {
	c := provider.Call{Path: "fastfetch " + path, Args: args, Flags: map[string]string{}}
	for i := 0; i < len(flags); i += 2 {
		c.Flags[flags[i]] = flags[i+1]
	}
	return c
}

func run(c provider.Call) contract.Outcome {
	return Provider.Handlers[c.Path](context.Background(), c)
}

func data(t *testing.T, c provider.Call) fields {
	t.Helper()
	c.Printer, c.JSON = testPrinter(t), true
	out := run(c)
	if len(out.Errors) != 0 {
		t.Fatalf("%s %v %v: unexpected errors: %+v", c.Path, c.Args, c.Flags, out.Errors)
	}
	return out.Data.(fields)
}

// human returns what a command prints without --json.
func human(t *testing.T, c provider.Call) string {
	t.Helper()
	var stdout bytes.Buffer
	c.Printer, c.Stdout = testPrinter(t), &stdout
	if out := run(c); len(out.Errors) != 0 {
		t.Fatalf("%s: unexpected errors: %+v", c.Path, out.Errors)
	}
	return stdout.String()
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func usage(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func failed(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitRuntime}
}
