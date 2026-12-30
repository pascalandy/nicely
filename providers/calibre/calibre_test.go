package calibre

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall takes the input first for each command.
func newCall(t *testing.T, verb string, f flags, input, output string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	args := []string{input, output}
	return provider.Call{Path: "calibre " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

type flags = map[string]string

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("live.json")
	var plan struct{ Fixtures map[string][]byte }
	if err != nil || json.Unmarshal(b, &plan) != nil || len(plan.Fixtures[name]) == 0 {
		t.Fatal("missing fixture", name, err)
	}
	return string(plan.Fixtures[name])
}

func tool(t *testing.T, action string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'ebook-convert (calibre 9.19.0)'; exit; fi\n" + action + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ebook-convert"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	uv := `#!/bin/sh
if [ "$1" = --version ]; then echo 'uv 0.14.0'; exit; fi
for arg in run --offline --no-cache --no-project --no-config --no-env-file --no-python-downloads --python /usr/bin/python3 -- python; do
  [ "$1" = "$arg" ] || exit 2
  shift
done
[ "$1" = "$PATH/ebook-convert" ] || exit 2
exec "$@"
`
	if err := os.WriteFile(filepath.Join(dir, "uv"), []byte(uv), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestBooks(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"epub", "pdf"}, {"pdf", "epub"}} {
		from, to := pair[0], pair[1]
		dir := t.TempDir()
		src := writeFile(t, dir+"/-book."+from, fixture(t, "book."+from))
		dst := dir + "/result." + to
		call := newCall(t, from+"-to-"+to, nil, src, dst)
		t.Setenv("PATH", t.TempDir())
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
		tool(t, "echo broken > \"$2\"")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
		valid := writeFile(t, t.TempDir()+"/result", fixture(t, "book."+to))
		action := "/bin/cp '" + valid + "' \"$2\""
		if from == "pdf" {
			action = `test "$3 $4 $5 $6" = "--pdf-header-skip 0 --pdf-footer-skip 0" || exit 18
` + action
		}
		tool(t, action)
		conflict := newCall(t, from+"-to-"+to, nil, src, dir+"/absent/out."+to)
		providertest.Refuses(t, Provider, conflict, contract.Verdict{Lead: "CALIBRE_INPUT_INVALID", Exit: 2}, dir)
		bad := newCall(t, from+"-to-"+to, nil, writeFile(t, dir+"/bad."+from, "broken"), dst)
		providertest.Refuses(t, Provider, bad, contract.Verdict{Lead: "CALIBRE_INPUT_INVALID", Exit: 2}, dir)
		for _, dry := range []string{"true", "false"} {
			call.Flags["dry-run"] = dry
			out := Provider.Handlers[call.Path](t.Context(), call)
			if v := registry(t).Decide(out); v.Exit != 0 {
				t.Fatal(v, out)
			}
			b, err := os.ReadFile(dst)
			if dry == "true" && !os.IsNotExist(err) || dry == "false" && (err != nil || string(b) != fixture(t, "book."+to)) {
				t.Fatal("publication", err)
			}
		}
	}
}

func TestCancel(t *testing.T) {
	dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
	tool(t, ": > '"+marker+"'; exec /bin/sleep 60")
	call := newCall(t, "epub-to-pdf", flags{"force": "true"}, writeFile(t, dir+"/x.epub", fixture(t, "book.epub")), writeFile(t, dir+"/old.pdf", "old"))
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
}

func TestPrerequisites(t *testing.T) {
	for _, name := range []string{"uv", "ebook-convert", "9.18.99", "9.19.0junk", "10.0", "unknown", "9.19.1", "10.0.0", "failed", "overflow"} {
		t.Run(name, func(t *testing.T) {
			tool(t, "exit 1")
			dir := os.Getenv("PATH")
			if name == "uv" || name == "ebook-convert" {
				must(t, os.Remove(filepath.Join(dir, name)))
			} else {
				probe := "echo 'ebook-convert (calibre " + name + ")'"
				switch name {
				case "failed":
					probe = "exit 17"
				case "overflow":
					probe = "/bin/head -c 1100000 /dev/zero"
				}
				writeFile(t, filepath.Join(dir, "ebook-convert"), "#!/bin/sh\nif [ \"$1\" = --version ]; then "+probe+"; exit; fi\nprintf 'Available recipes:\\n\\tOne\\n1 recipes available\\n'\n")
			}
			c := newCall(t, "list-recipes", nil, "", "")
			c.Args = nil
			if name == "9.19.1" || name == "10.0.0" {
				check(t, c, "", 0)
				return
			}
			check(t, c, contract.PrereqMissing, 78)
			d := t.TempDir()
			c = newCall(t, "epub-to-pdf", nil, writeFile(t, d+"/book.epub", fixture(t, "book.epub")), d+"/out.pdf")
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
		})
	}
}
