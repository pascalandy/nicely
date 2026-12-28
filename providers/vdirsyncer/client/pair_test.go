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

func newPairRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, side := range []string{"left", "right", "status"} {
		if err := os.Mkdir(filepath.Join(root, side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestPairLayout(t *testing.T) {
	root := newPairRoot(t)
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
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if got, err := Inspect(alias); err != nil || got != p {
		t.Fatalf("alias returned %+v, %v, want %+v", got, err, p)
	}
	if _, err = destination(p.Root, filepath.Join(root, "left", "out")); !errors.Is(err, ErrOutput) {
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

func TestInvalidPairFiles(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"right/event.ics", "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n"},
		{"right/bad.vcf", "BEGIN:VCARD\nFN:\xff\nEND:VCARD\n"},
		{"config", ""},
		{"left/extra", ""},
		{"right/extra", ""},
		{"status/extra", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := newPairRoot(t)
			card := []byte("BEGIN:VCARD\nFN:Local\nEND:VCARD\n")
			if err := os.WriteFile(filepath.Join(root, "left/person.vcf"), card, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, tc.path), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(root); !errors.Is(err, ErrInput) {
				t.Fatalf("Inspect returned %v, want ErrInput", err)
			}
		})
	}
}

func TestLinkedPairDirectories(t *testing.T) {
	for _, name := range []string{"left", "right", "status"} {
		t.Run(name, func(t *testing.T) {
			root := newPairRoot(t)
			dir := filepath.Join(root, name)
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), dir); err != nil {
				t.Fatal(err)
			}
			if _, err := Inspect(root); !errors.Is(err, ErrInput) {
				t.Fatalf("Inspect returned %v, want ErrInput", err)
			}
		})
	}
}
