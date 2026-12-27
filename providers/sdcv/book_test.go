package sdcv

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/sdcv/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// Refuses requires a dry run. These read-only commands have only run mode.
func snapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%q %v", path, d.Type())
		if d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "%q", data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

const (
	meta  = "StarDict's dict ifo file\nversion=2.4.2\nwordcount=1\nidxfilesize=14\nbookname=One\nsametypesequence=m\n"
	index = "apple\x00\x00\x00\x00\x00\x00\x00\x00\x05"
)

func packed(t *testing.T, data, extra string) string {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Extra = []byte(extra)
	if _, err := w.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func writeBook(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for ext, data := range files {
		if err := os.WriteFile(base+ext, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIncompleteBook(t *testing.T) {
	gz, dz := packed(t, index, ""), packed(t, "fruit", "")
	for _, tc := range []struct{ name, ext, value string }{
		{"missing", ".ifo", meta},
		{"header", ".ifo", "wrong\n" + meta},
		{"cut-meta", ".ifo", meta[:35]},
		{"version", ".ifo", strings.Replace(meta, "2.4.2", "4.0", 1)},
		{"name", ".ifo", strings.Replace(meta, "One", "", 1)},
		{"count", ".ifo", strings.Replace(meta, "count=1", "count=2", 1)},
		{"zero", ".ifo", strings.Replace(meta, "count=1", "count=0", 1)},
		{"size", ".ifo", strings.Replace(meta, "14", "13", 1)},
		{"offset-bits", ".ifo", meta + "idxoffsetbits=64\n"},
		{"empty-index", ".idx", ""},
		{"empty-data", ".dict", ""},
		{"cut-index", ".idx", index[:13]},
		{"word", ".idx", strings.Repeat("a", 14)},
		{"offset", ".idx", index[:9] + "\xff" + index[10:]},
		{"short-size", ".idx", index[:13] + "\x04"},
		{"zero-size", ".idx", index[:13] + "\x00"},
		{"cut-data", ".dict", "frui"},
		{"utf8", ".dict", "frui\xff"},
		{"gzip", ".idx.gz", "bad"},
		{"cut-gzip", ".idx.gz", gz[:len(gz)-1]},
		{"cut-dz", ".dict.dz", dz[:len(dz)-8]},
		{"crc", ".dict.dz", dz[:len(dz)-8] + "xxxx" + dz[len(dz)-4:]},
		{"table", ".dict.dz", packed(t, "fruit", "RA\x06\x00\x01\x00\x05\x00\x01\x00")},
		{"cut-syn", ".syn", "a\x00"},
		{"syn-index", ".syn", "a\x00\x00\x00\x00\x01"},
		{"missing-syn", ".ifo", meta + "synwordcount=1\n"},
		{"cycle", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call, r := setup(t, "echo '[]'")
			root := call.Args[0]
			files := map[string]string{".ifo": meta, ".idx": index, ".dict": "fruit"}
			switch tc.ext {
			case ".idx.gz":
				delete(files, ".idx")
			case ".dict.dz":
				delete(files, ".dict")
			case ".syn":
				files[".ifo"] += "synwordcount=1\n"
			case "":
				if err := os.Symlink(root, root+"/loop"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "missing" {
				files = map[string]string{}
			}
			if tc.ext != "" {
				files[tc.ext] = tc.value
			}
			writeBook(t, root+"/one", files)
			before := snapshot(t, root)
			for _, path := range []string{"sdcv lookup", "sdcv list"} {
				call.Path = path
				if path == "sdcv list" {
					call.Args = call.Args[:1]
				}
				for _, call.JSON = range []bool{false, true} {
					v := r.Decide(read(t.Context(), call))
					if v.Lead != client.InvalidDirectory || v.Exit != contract.ExitUsage || snapshot(t, root) != before {
						t.Fatalf("%s json=%t: %+v", path, call.JSON, v)
					}
				}
			}
		})
	}
}

func TestLinkedBooks(t *testing.T) {
	call, r := setup(t, `test -f "$7/link/-one.idx" && test -f "$7/link/-one.dict" || exit 9
 shift 7
 test "$1 $2 $3 $4 $5" = "-u One -e -- $EXPECTED_QUERY" || exit 9
 echo '[]'; exit 2`)
	root := call.Args[0]
	t.Chdir(root)
	for _, dir := range []string{"books", "books/sub", "source"} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("books/sub", "-folder"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../source", "books/link"); err != nil {
		t.Fatal(err)
	}
	writeBook(t, "source/-one", map[string]string{".ifo": meta + "synwordcount=1\n", ".idx.gz": packed(t, index, ""), ".dict.dz": packed(t, "fruit", ""), ".syn": "a\x00\x00\x00\x00\x00"})
	call.Flags = map[string]string{"dictionary": "One", "exact": "true"}
	call.Args = []string{"-folder/..", "fuzzy:-apple"}
	before := snapshot(t, root)
	for _, call.JSON = range []bool{false, true} {
		for _, call.Args[1] = range []string{"-apple", "fuzzy:-apple"} {
			t.Setenv("EXPECTED_QUERY", strings.Replace(call.Args[1], "fuzzy:", "/", 1))
			call.Stdout = &bytes.Buffer{}
			if v := r.Decide(read(t.Context(), call)); v.Exit != 0 || snapshot(t, root) != before {
				t.Fatalf("%+v", v)
			}
		}
	}
}
