package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"testing"
)

func TestList(t *testing.T) {
	for s, want := range map[string]bool{"": true, "/a node_modules (0 installed)\n": true, "/a node_modules (1 installed)\n└── @team/foo@1.0.0\n": true, "garbage": false, "/a node_modules (1 installed)\n": false, "/a node_modules (0 installed)\n└── demo@1\n": false} {
		if _, ok := parseList(s); ok != want {
			t.Errorf("%q: %v", s, ok)
		}
	}
}

func TestVerify(t *testing.T) {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Size: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := verify("pack", bytes.NewReader(b.Bytes())); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"pack", "build", "compile"} {
		if verify(op, bytes.NewReader(b.Bytes()[:b.Len()-1])) == nil {
			t.Fatal(op)
		}
	}
}

func TestSectionBounds(t *testing.T) {
	for _, tc := range []struct {
		offset, size uint64
		ok           bool
	}{{0, 0, false}, {2, 8, true}, {2, 9, false}, {11, 1, false}, {1, ^uint64(0), false}} {
		if (sectionBounds(10, tc.offset, tc.size) == nil) != tc.ok {
			t.Fatal(tc)
		}
	}
}
