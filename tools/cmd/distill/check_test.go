package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllProviderRecords(t *testing.T) {
	results, err := checkProviders(filepath.Join("..", "..", "..", "providers"), "--all")
	if err != nil || len(results) == 0 {
		t.Fatalf("official records: %v", err)
	}
	seen := map[string]bool{}
	for _, result := range results {
		seen[result.Tool] = true
		if len(result.Diagnostics) > 0 {
			t.Errorf("%s: %+v", result.Tool, result.Diagnostics)
		}
	}
	for _, name := range []string{"autoeditor", "editly", "ffmpeg", "handbrake", "mpv", "qpdf", "subliminal"} {
		if !seen[name] {
			t.Errorf("missing required provider records for %s", name)
		}
	}
}

func TestCheckOffline(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "example")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) string {
		if err := os.WriteFile(filepath.Join(path, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	}
	inspect := func() result {
		t.Helper()
		got, err := checkProviders(parent, "example")
		if err != nil || len(got) != 1 {
			t.Fatalf("check: %v %v", got, err)
		}
		return got[0]
	}
	write("intake.toml", "# Facts")
	if got := inspect(); len(got.Diagnostics) == 0 {
		t.Fatal("accepted absent progress")
	}
	skill := "skill='" + strings.Repeat("e", 40) + "'\n"
	row := "[[jobs]]\nid='inspect'\nsource='inspect'\nclass='command'\nstatus='missing'\n"
	legacy := skill + "[[waves]]\nid=1\nchosen='all'\n" + row
	write("progress.toml", legacy)
	if got := inspect(); !got.Legacy || len(got.Diagnostics) != 0 {
		t.Fatalf("legacy: %+v", got)
	}
	write("progress.toml", legacy+"owner=8\n")
	if got := inspect(); len(got.Diagnostics) == 0 || got.Diagnostics[0].Job != "inspect" || !strings.Contains(got.Diagnostics[0].Field, "owner") {
		t.Fatalf("invalid owner: %+v", got)
	}
	versions := "format_version=1\ncontract_version=1\n"
	source := write("source.txt", "inspect")
	inv := write("inventory.toml", versions+fmt.Sprintf(`
[tool]
requested="example"
executable="example"
public_name="example"
version="1"
[[sources]]
id="manual"
kind="manual"
location="source.txt"
revision="1"
sha256=%q
items=["inspect"]
[[jobs]]
id="inspect"
class="command"
depends_on=[]
[[coverage]]
id="inspect"
source_id="manual"
kind="operation"
source="inspect"
target="result"
job="inspect"
flags=[]
`, source))
	pin := write("selection.toml", versions+fmt.Sprintf("inventory_sha256=%q\nrequest='all'\n[[waves]]\nid=1\nchosen='all'\nselected=['inspect']\n", inv))
	write("progress.toml", versions+skill+fmt.Sprintf("selection_sha256=%q\n", pin)+row)
	if got := inspect(); len(got.Diagnostics) == 0 {
		t.Fatal("accepted scope without independent pin")
	}
	write("selection.sha256", pin+"\n")
	if got := inspect(); got.Legacy || len(got.Diagnostics) > 0 || got.Expected != 1 || got.Tested != 0 || len(got.Missing) != 1 {
		t.Fatalf("unfinished: %+v", got)
	}
	write("progress.toml", legacy)
	if got := inspect(); len(got.Diagnostics) == 0 {
		t.Fatal("legacy downgrade accepted")
	}
	for _, name := range []string{"../example", "unknown", "."} {
		if _, err := checkProviders(parent, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}
