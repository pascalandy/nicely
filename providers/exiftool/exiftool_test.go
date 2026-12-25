package exiftool

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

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

// installFake puts one ExifTool on PATH. It answers the version and the signature of a
// file, then runs script with the path of -o in $out.
func installFake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	text := `#!/bin/sh
[ "$3" = -ver ] || [ "$1" = -ver ] && { echo 13.68; exit 0; }
case " $* " in *" -validate "*|*" -j "*) [ -z "$FAKE_LATE" ] || [ -e late.done ] || { echo late > "$FAKE_LATE"; : > late.done; } ;; esac
case " $* " in *" -ImageDataHash "*)
  printf 'FileType: %s\nImageDataHash: h\n' "${FAKE_KIND:-JPEG}"
  case "$*" in *-validate*) [ -z "$FAKE_WARNING" ] || printf "$FAKE_WARNING\n" ;; esac; exit 0;;
*" -All:*GPS* "*) echo '[{"SourceFile":"x"'"$FAKE_POSITION"'}]'; exit 0;;
esac
prev=; out=
for word in "$@"; do [ "$prev" = -o ] && out=$word; prev=$word; done
` + script
	if err := os.WriteFile(filepath.Join(bin, "exiftool"), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func flags(pairs ...string) map[string]string {
	set := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		set[pairs[i]] = pairs[i+1]
	}
	return set
}

func list(name string, values ...string) map[string][]string {
	return map[string][]string{name: values}
}

func verdict(t *testing.T, call provider.Call) contract.Verdict {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry().Decide(Provider.Handlers[call.Path](t.Context(), call))
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestLocalizedText(t *testing.T) {
	photo := write(t, filepath.Join(t.TempDir(), "photo.jpg"), "photo")
	installFake(t, `printf '[{"SourceFile":"p","IFD0:Artist":"Ada\\u001b[2J"}]'`)
	var stdout bytes.Buffer
	call := provider.Call{Path: "exiftool read", Args: []string{photo}, Stdout: &stdout, Printer: testPrinter(t)}
	if out := handleRead(t.Context(), call); len(out.Errors) != 0 || !strings.Contains(stdout.String(), "IFD0:Artist: Ada [2J") {
		t.Fatalf("got %+v %q", out, stdout.String())
	}
	stdout.Reset()
	installFake(t, `echo new > "$out"; echo "    1 image files created"`)
	call.Path, call.Args, call.Flags = "exiftool strip", []string{photo, photo + ".jpg"}, flags("dry-run", "true")
	if out := Provider.Handlers[call.Path](t.Context(), call); len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Planned output") {
		t.Fatalf("got %+v %q", out, stdout.String())
	}
}
