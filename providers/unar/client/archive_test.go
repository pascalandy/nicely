package client

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"os"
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
			if intact(path) != (cut == 0) {
				t.Fatalf("%s cut %d", tc.name, cut)
			}
		}
	}
}
