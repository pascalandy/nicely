package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNoReplace(t *testing.T) {
	root := t.TempDir()
	output, err := destination(filepath.Join(root, "input"), filepath.Join(root, "new"))
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "stage")
	for _, path := range []string{stage, output} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := publishDir(stage, output); !errors.Is(err, os.ErrExist) {
		t.Fatalf("competing empty folder replaced: %v", err)
	}
	if _, err := os.Stat(stage); err != nil {
		t.Fatal(err)
	}
}

func TestPairLayout(t *testing.T) {
	root := t.TempDir()
	for _, side := range []string{"left", "right", "status"} {
		if err := os.Mkdir(filepath.Join(root, side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("left/person.vcf", "BEGIN:VCARD\r\nFN:Local\r\nEND:VCARD\r\n")
	write("status/demo.metadata", "{}")
	p, err := Inspect(root)
	if err != nil || p.Extension != ".vcf" || p.Left != 1 || p.Right != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err = destination(root, filepath.Join(root, "left", "out")); !errors.Is(err, ErrOutput) {
		t.Fatal(err)
	}
	if err = os.Symlink("../left/person.vcf", filepath.Join(root, "right/person.vcf")); err != nil {
		t.Fatal(err)
	}
	if _, err = Inspect(root); !errors.Is(err, ErrInput) {
		t.Fatal("accepted a link")
	}
}

func TestMalformedResponses(t *testing.T) {
	p := Pair{Root: t.TempDir(), Extension: ".ics"}
	for _, data := range []string{"{", `{"storages":[{},{}]}`, `{"storages":null}`} {
		if !errors.Is(p.verifyConfig([]byte(data)), ErrResult) {
			t.Fatalf("accepted %s", data)
		}
	}
	if err := os.Mkdir(filepath.Join(p.Root, "status"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "status/demo.collections"), []byte(`{"cache_key":"x","collections":[null]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.validCache() {
		t.Fatal("accepted a malformed mapping")
	}
}

func TestMetadataOnBothSides(t *testing.T) {
	p := Pair{Root: t.TempDir()}
	meta := map[string]string{"displayname": "Agenda"}
	for _, side := range []string{"left", "right"} {
		dir := filepath.Join(p.Root, side)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if p.matchesMetadata(meta) {
			t.Fatal("accepted a missing display name")
		}
		if err := os.WriteFile(filepath.Join(dir, "displayname"), []byte("Agenda\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !p.matchesMetadata(meta) {
		t.Fatal("rejected synchronized display names")
	}
}
