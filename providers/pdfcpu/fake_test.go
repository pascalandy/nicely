package pdfcpu

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers like pdfcpu 0.16.4. Its PDF is a text whose first line gives the number of pages and one mark.
// An extra script can act first. The variable out holds the last path.
const fake = `#!/bin/sh
if [ "$1" = version ]; then echo 'version: 0.16.4'; exit 0; fi
[ "$1 $2 $3" = "--conf disable --offline" ] || exit 9
shift 3
for last; do case "$last" in */*) out="$last";; esac; done
write() { printf '%%PDF-1.7 %s %s\n%%%%EOF\n' "$1" "$2" > "$out"; }
EXTRA
command="$1 $2"
case "$command" in
validate*) read -r head pages mark < "$out"; [ "$head" = %PDF-1.7 ] || { echo 'xref table: no header version available' >&2; exit 1; };;
'info --json')
  comma=
  printf '{"infos":['
  files=
  for file; do
    [ -z "$files" ] || { read -r head pages mark < "$file"; printf '%s{"version":"1.7","pageCount":%s,"unit":"points","encrypted":%s}' "$comma" "$pages" "${mark:-false}"; comma=,; }
    [ "$file" != -- ] || files=1
  done
  echo ']}';;
'boxes list')
  read -r head pages mark < "$out"
  page=1
  while [ "$page" -le "$pages" ]; do
    printf 'Page %s: rot=+0 orientation:portrait\n  MediaBox (points) (0.00, 0.00, 200.00, 300.00) w=200.00 h=300.00 ar=0.67 \n   CropBox (points) (0.00, 0.00, 200.00, 300.00) w=200.00 h=300.00 ar=0.67 (default)\n\n' "$page"
    page=$((page + 1))
  done;;
'extract --mode=content') for page in 1 2 3; do echo "page $page" > "$out/x_Content_page_$page.txt"; done;;
'images list') echo '0 images available';;
'split '*) for page in 1 2 3; do printf '%%PDF-1.7 1\n%%%%EOF\n' > "$5/x_$page.pdf"; done;;
*) write 3;;
esac
`

const sample = "%PDF-1.7 3\n%%EOF\n"

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "pdfcpu"), strings.Replace(fake, "EXTRA", extra, 1))
	if err := os.Chmod(filepath.Join(bin, "pdfcpu"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("TMPDIR", t.TempDir())
}

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The catalog and the manifest are large, so the tests read each one once.
var (
	english = sync.OnceValues(func() (*i18n.Printer, error) {
		sub, err := fs.Sub(locales, "locales")
		if err != nil {
			return nil, err
		}
		bundle, err := i18n.Load(i18n.Locales(), sub)
		if err != nil {
			return nil, err
		}
		return bundle.Printer("en"), nil
	})
	codes = sync.OnceValues(func() (contract.Registry, error) {
		m, err := contract.ParseManifest(manifest, "")
		return m.Registry(), err
	})
)

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	p, err := english()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	r, err := codes()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func outcome(t *testing.T, call provider.Call) contract.Outcome {
	t.Helper()
	call.Printer = printer(t)
	return Provider.Handlers[call.Path](t.Context(), call)
}

type flags = map[string]string
