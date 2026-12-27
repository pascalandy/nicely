package file

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestRead(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MAGIC", "bogus")
	t.Setenv("POSIXLY_CORRECT", "1")
	for name, version := range map[string]string{"file": "5.48", "sha256sum": "9.12", "gzip": "1.15", "bzip2": "1.0.8", "xz": "5.8.5"} {
		script := "#!/bin/bash\nif [ \"$1\" = --version ]; then echo " + version + "; exit 0; fi\n" + `
[ -z "${MAGIC+x}${POSIXLY_CORRECT+x}" ] || exit 3
for arg do last=$arg; done
case "$last" in
 mixed) echo 'could not be read; did NOT match' >&2; exit 1;;
 malformed) echo 'improperly formatted; did NOT match' >&2; exit 1;;
 invalid) echo 'no properly formatted checksum lines found' >&2; exit 1;;
 unreadable) echo 'could not be read' >&2; exit 1;;
 unknown) echo unexpected >&2; exit 1;;
 truncated) printf 'ASCII te';;
 damaged) echo 'ERROR:[xzlib: unxz error 9]';;
 tailbz|tailgz)
   if [ "$1" = -t ]; then
     if [ "$last" = tailbz ]; then echo 'bzip2: tailbz: trailing garbage after EOF ignored' >&2; exit 0; fi
     echo 'gzip: tailgz: decompression OK, trailing garbage ignored' >&2; exit 2
   fi
   echo 'ASCII text';;
 stream) [ "$1" = -t ] && exit 1; echo 'ASCII text';;
 ./-dash|link/../sample) [ -f "$last" ] || exit 4; echo 'ASCII text';;
 *) exit 5;;
esac
`
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("nested/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nested/sub", "link"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"nested/sample", "-dash", "mixed", "malformed", "invalid", "unreadable", "unknown", "truncated", "damaged", "stream", "tailbz", "tailgz"} {
		data := "sample"
		if path == "tailgz" {
			data = "\x1f\x8b"
		}
		if path == "tailbz" {
			data = "BZh"
		}
		if path == "stream" {
			data = "\xfd7zXZ\x00"
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		job, path string
		code      contract.Code
		exit      contract.ExitCode
	}{
		{"check", "mixed", "FILE_MISMATCH", 1},
		{"check", "malformed", "FILE_MISMATCH", 1},
		{"check", "invalid", "FILE_LIST", 2},
		{"check", "unreadable", "FILE_LIST", 2},
		{"check", "unknown", contract.Runtime, 1},
		{"identify", "truncated", contract.Runtime, 1},
		{"inside", "damaged", "FILE_INPUT", 2},
		{"inside", "stream", "FILE_INPUT", 2},
		{"inside", "tailgz", "FILE_INPUT", 2},
		{"inside", "tailbz", "FILE_INPUT", 2},
		{"identify", "missing/../-dash", "FILE_INPUT", 2},
		{"identify", "link/../sample", "", 0},
		{"identify", "-dash", "", 0},
	} {
		for _, json := range []bool{false, true} {
			var stdout bytes.Buffer
			call := provider.Call{Printer: testPrinter(t), Path: "file " + tc.job, Args: []string{tc.path}, JSON: json, Stdout: &stdout}
			out := Provider.Handlers[call.Path](t.Context(), call)
			got := m.Registry().Decide(out)
			want := ""
			if !json && tc.exit == 0 {
				want = "\"ASCII text\"\n"
			}
			if got.Exit != tc.exit || got.Lead != tc.code || stdout.String() != want {
				t.Errorf("%s JSON=%t got %v %q, want %s %d %q", tc.path, json, got, stdout.String(), tc.code, tc.exit, want)
			}
		}
	}
}
