package client

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"
)

func TestEndRecords(t *testing.T) {
	var z, b bytes.Buffer
	zw := zip.NewWriter(&z)
	member, err := zw.Create("note")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = member.Write([]byte("test")); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(&b)
	if err = tw.WriteHeader(&tar.Header{Name: "note", Size: 4, Mode: 0o600}); err != nil {
		t.Fatal(err)
	}
	if _, err = tw.Write([]byte("test")); err != nil {
		t.Fatal(err)
	}
	if err = tw.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
		cut  int
	}{{"a.zip", z.Bytes(), 22}, {"a.tar", b.Bytes(), 1024}} {
		path := t.TempDir() + "/" + tc.name
		for _, cut := range []int{0, tc.cut} {
			if err := os.WriteFile(path, tc.data[:len(tc.data)-cut], 0o600); err != nil {
				t.Fatal(err)
			}
			if intact(t.Context(), path, true) != (cut == 0) {
				t.Fatalf("%s cut %d", tc.name, cut)
			}
		}
	}
}

func TestPAXPaths(t *testing.T) {
	for _, name := range []string{"note.txt", "été.txt", strings.Repeat("a", 118)} {
		var plain, compressed bytes.Buffer
		tw := tar.NewWriter(&plain)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Format: tar.FormatPAX}); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		gz := gzip.NewWriter(&compressed)
		if _, err := gz.Write(plain.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		if name == "note.txt" {
			path := t.TempDir() + "/truncated.tar.gz"
			if err := os.WriteFile(path, compressed.Bytes()[:compressed.Len()-1], 0o600); err != nil {
				t.Fatal(err)
			}
			if intact(t.Context(), path, true) {
				t.Fatal("accepted truncated gzip trailer")
			}
		}
		for ext, data := range map[string][]byte{".tar": plain.Bytes(), ".tar.gz": compressed.Bytes(), ".tgz": compressed.Bytes()} {
			path := t.TempDir() + "/archive" + ext
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if ext != ".tar" && !intact(t.Context(), path, false) {
				t.Error("outer gzip stream rejected")
			}
			if intact(t.Context(), path, true) != (name == "note.txt") {
				t.Errorf("%s %q: incorrect PAX handling", ext, name)
			}
		}
	}
}
