package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestLoadSelectedAnswersAsOneByOne proves that reading providers together
// keeps their order and gives each one the answer that loadProvider gives
// alone, broken ones included. just race runs it with the race detector.
func TestLoadSelectedAnswersAsOneByOne(t *testing.T) {
	const source = "../../testdata/providers/hello"
	manifest, err := os.ReadFile(filepath.Join(source, "manifest.toml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bundled := &provider{slug: "bundled", bundled: true}
	selected := []*provider{bundled}
	for i := range 5 * maxLoads {
		path := filepath.Join(dir, fmt.Sprint(i), executablePrefix+"hello")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		text := manifest
		switch i % 4 {
		case 1:
			text = []byte("domain = ")
		case 2:
			text = nil
		}
		if text != nil {
			if err := os.WriteFile(path+".toml", text, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if i%4 != 3 {
			if err := os.CopyFS(path+".locales", os.DirFS(filepath.Join(source, "locales"))); err != nil {
				t.Fatal(err)
			}
		}
		selected = append(selected, &provider{slug: "hello", path: path})
	}
	var alone []*provider
	valid := 0
	for _, e := range selected[1:] {
		one := loadProvider(e.slug, e.path)
		if one.broken == nil {
			valid++
		}
		alone = append(alone, one)
	}
	if valid != len(alone)/4 {
		t.Fatalf("%d of %d fixtures are valid, want one in four", valid, len(alone))
	}
	together := loadSelected(selected)
	if together[0] != bundled {
		t.Error("loadSelected replaced the bundled provider")
	}
	for i, got := range together[1:] {
		want := alone[i]
		if got.path != want.path || got.file != want.file || !reflect.DeepEqual(got.broken, want.broken) || !reflect.DeepEqual(got.manifest, want.manifest) {
			t.Errorf("provider %d: together %q, %v, alone %q, %v", i, got.path, got.broken, want.path, want.broken)
		}
	}
}
