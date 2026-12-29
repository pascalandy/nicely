package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/finish"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func TestAllProviderRecords(t *testing.T) {
	results, err := offline(filepath.Join("..", "..", "..", "providers"), "--all")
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
	repo := t.TempDir()
	parent := filepath.Join(repo, "providers")
	path := filepath.Join(parent, "example")
	graph := "[tool.Example]\nkind='cli'\nstatus='distilled'\nprovider='example'\n"
	guide := "---\nname: use-nicely\ndescription: Use when asked for Nicely tasks.\n---\n[Files](references/files.md)\n"
	const page = "skills/use-nicely/references/files.md"
	const tasks = "| Provider | Tasks |\n|---|---|\n| `example` | Inspect local files. |\n"
	register := func(file, data string) {
		t.Helper()
		target := filepath.Join(repo, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	register(finish.GraphFile, graph)
	register(finish.GuideFile, guide)
	register(page, tasks)
	if err := os.MkdirAll(path, 0o700); err != nil {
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
	write("intake.toml", "[[facts]]\nkind='unknown'\nstatement='Pending'")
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
	for _, name := range []string{"source.txt", "progress.toml"} {
		t.Run("symlink "+name, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join(path, name))
			if err != nil {
				t.Fatal(err)
			}
			target := name + ".saved"
			if err := os.WriteFile(filepath.Join(path, target), original, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(path, name)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(path, name)); err != nil {
				t.Fatal(err)
			}
			got := inspect()
			if len(got.Diagnostics) == 0 || !strings.Contains(fmt.Sprint(got.Diagnostics), name) || !strings.Contains(fmt.Sprint(got.Diagnostics), "regular file") {
				t.Errorf("accepted symlink %s: %+v", name, got)
			}
			if err := os.Remove(filepath.Join(path, name)); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, name), original, 0o600); err != nil {
				t.Fatal(err)
			}
		})
	}
	// Records alone need no registration, and a manifest makes it required.
	register(finish.GraphFile, strings.Replace(graph, "distilled", "candidate", 1))
	if got := inspect(); len(got.Diagnostics) != 0 {
		t.Fatalf("records without a manifest: %+v", got)
	}
	register(finish.GraphFile, graph)
	register("providers/example/client/main.go", "package client")
	register("providers/example/main.go", "package example\nimport \"github.com/pascalandy/nicely/providers/example/client\"")
	register("providers/example/skill/SKILL.md", "Use `ncly example inspect`.")
	manifest := versions + `domain="example"
[[commands]]
path="example"
summary="example.summary"
[[commands]]
path="example inspect"
summary="example.inspect"
effects={user_writes=false, network=false, paid=false}
[commands.result.schema]
type="object"
required=["count"]
properties={count={type="integer"}}
`
	write("manifest.toml", manifest)
	if got := inspect(); len(got.Diagnostics) != 0 {
		t.Fatalf("registered provider: %+v", got)
	}
	register("providers/example/direct.go", "package example\nimport \"os/exec\"")
	if got := inspect(); len(got.Diagnostics) != 1 || got.Diagnostics[0].Field != "client_boundary" {
		t.Fatalf("direct import: %+v", got)
	}
	register("providers/example/direct.go", "package example")
	write("manifest.toml", strings.Replace(manifest, "required=[\"count\"]", "required=[\"absent\"]", 1))
	if got := inspect(); len(got.Diagnostics) != 1 || got.Diagnostics[0].Field != "schema_incomplete" {
		t.Fatalf("missing property: %+v", got)
	}
	write("manifest.toml", manifest)
	write("live.json", `{"Cases":[{"ID":"read","Assertions":[{"Job":"inspect","ID":"inspect","Args":["inspect","--json"],"Expected":{"Fields":{"count":1}}}]}]}`)
	if got := inspect(); len(got.Diagnostics) != 0 || got.Planned != 1 || got.Tested != 0 || got.Declared != 0 || got.Verified != 0 {
		t.Fatalf("proof states: %+v", got)
	}
	for _, tc := range []struct{ file, data string }{
		{finish.GraphFile, strings.Replace(graph, "distilled", "candidate", 1)},
		{finish.GraphFile, strings.Replace(graph, "provider='example'", "provider='other'", 1)},
		{page, strings.Replace(tasks, "Inspect local files.", "", 1)},
		{finish.GuideFile, strings.Replace(guide, "use-nicely", "other", 1)},
	} {
		register(tc.file, tc.data)
		if got := inspect(); len(got.Diagnostics) != 1 || got.Diagnostics[0].File != tc.file || got.Expected != 1 {
			t.Errorf("unregistered in %s: %+v", tc.file, got)
		}
		if all, err := checkProviders(parent, "--all"); err != nil || len(all) != 1 || len(all[0].Diagnostics) != 1 {
			t.Errorf("every provider, unregistered in %s: %+v %v", tc.file, all, err)
		}
		register(finish.GraphFile, graph)
		register(finish.GuideFile, guide)
		register(page, tasks)
	}
	write("progress.toml", legacy)
	if got := inspect(); len(got.Diagnostics) == 0 {
		t.Fatal("legacy downgrade accepted")
	}
	for _, name := range []string{"inventory.toml", "selection.toml", "selection.sha256"} {
		if err := os.Remove(filepath.Join(path, name)); err != nil {
			t.Fatal(err)
		}
	}
	if got := inspect(); len(got.Diagnostics) == 0 || got.Diagnostics[0].Field != "format_version" {
		t.Fatalf("built provider accepted versionless progress after removing all pins: %+v", got)
	}
	for _, name := range []string{"../example", "unknown", "."} {
		if _, err := checkProviders(parent, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

// A file below a link or below another repository is no file of the candidate: git stores none there.
func TestRegularFilesRefuseForeignFolders(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain/deep/file.txt", "other/file.txt", "other/.git/HEAD"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("plain", filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	files := regularFiles{root}
	if data, err := files.ReadFile("plain/deep/file.txt"); err != nil || string(data) != "content" {
		t.Fatalf("plain folders: %q, %v", data, err)
	}
	for _, name := range []string{"linked/deep/file.txt", "other/file.txt"} {
		if _, err := files.ReadFile(name); !errors.Is(err, records.ErrRegularFile) {
			t.Errorf("%s: read a file that git does not store there: %v", name, err)
		}
	}
}
