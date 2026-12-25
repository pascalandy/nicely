package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
)

func putInit(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func initFixture(t *testing.T, tool, exe string) (string, InitOptions) {
	t.Helper()
	base, err := filepath.EvalSymlinks(testutil.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "repo")
	input := filepath.Join(base, "input")
	putInit(t, filepath.Join(repo, "docs/tool-graph/graph.toml"), `[tool.jq]
kind="cli"
[tool.qpdf]
kind="cli"
provider="qpdf"
[tool.imagemagick]
kind="cli"
executable="magick"
[tool.curl]
kind="cli"
[tool.ripgrep-all]
kind="cli"
executable="rga"
`)
	putInit(t, filepath.Join(repo, "providers/qpdf/manifest.toml"), "[[commands]]\npath='qpdf'\n")
	source := "inspect\nlocal\n"
	putInit(t, filepath.Join(input, "source.txt"), source)
	versions := "format_version=1\ncontract_version=1\n"
	inv := versions + "[tool]\nrequested=" + quoteInit(tool) + "\npublic_name=" + quoteInit(tool) + "\nexecutable=" + quoteInit(exe) + "\nversion='1'\n"
	inv += "[[sources]]\nid='help'\nkind='help'\nlocation='source.txt'\nrevision='1'\nsha256=" + quoteInit(digest([]byte(source))) + "\nitems=['inspect','local']\n"
	for _, id := range []string{"inspect", "local"} {
		inv += "[[jobs]]\nid='" + id + "'\nclass='command'\ndepends_on=[]\n"
	}
	for _, id := range []string{"inspect", "local"} {
		inv += "[[coverage]]\nid='" + id + "'\nsource_id='help'\nkind='operation'\nsource='" + id + "'\nflags=[]\ntarget='result'\njob='" + id + "'\n"
	}
	putInit(t, filepath.Join(input, "inventory.toml"), inv)
	sel := versions + "inventory_sha256=" + quoteInit(digest([]byte(inv))) + "\nrequest='Inspect and work locally'\n[[waves]]\nid=1\nchosen='Inspect and work locally'\nselected=['inspect','local']\n"
	putInit(t, filepath.Join(input, "selection.toml"), sel)
	return repo, InitOptions{Mode: "new", ID: "trial-a", Workspace: filepath.Join(base, "trial-a"), Input: input, SelectionSHA256: digest([]byte(sel))}
}

func quoteInit(s string) string { data, _ := json.Marshal(s); return string(data) }

func treeInit(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[path] = digest(data)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func TestInitUserPath(t *testing.T) {
	repo, o := initFixture(t, "jq", "jq")
	out, diagnostic := new(bytes.Buffer), new(bytes.Buffer)
	args := []string{"start", "jq", "--mode", "new", "--attempt", o.ID, "--workspace", o.Workspace, "--input", o.Input, "--jobs", "Inspect and work locally", "--repo", repo}
	if code := run(args, out, diagnostic); code != 0 {
		t.Fatalf("new exit %d: %s", code, diagnostic)
	}
	a, err := LoadAttempt(o.Workspace, "jq")
	if err != nil {
		t.Fatal(err)
	}
	if a.Record.Grants != (access.Grants{}) || a.Record.Target != filepath.Join(o.Workspace, "target") || len(a.Frozen.Expected(0)) != 2 {
		t.Fatalf("attempt: %+v", a)
	}
	putInit(t, filepath.Join(o.Workspace, "review.json"), `{"review_round":2}`)
	putInit(t, filepath.Join(o.Workspace, "evidence/inspect.json"), `{"status":"passed"}`)
	putInit(t, filepath.Join(a.Record.Target, "retained.txt"), "retained target")
	before := treeInit(t, filepath.Dir(repo))
	restart := InitOptions{Mode: "restart", ID: o.ID, Workspace: o.Workspace}
	if _, err := InitAttempt("/missing-checkout", "jq", restart); err != nil {
		t.Fatal(err)
	}
	if after := treeInit(t, filepath.Dir(repo)); !reflect.DeepEqual(before, after) {
		t.Fatal("restart changed files")
	}
	for _, modify := range []func(*InitOptions){
		func(o *InitOptions) { o.ID = "other" },
		func(o *InitOptions) { o.SelectionSHA256 = strings.Repeat("a", 64) },
		func(o *InitOptions) { o.Grants = &access.Grants{Dependencies: true} },
		func(o *InitOptions) { o.Input = "/other" },
		func(o *InitOptions) { o.Jobs = "all" },
	} {
		bad := restart
		modify(&bad)
		if _, err := InitAttempt(repo, "jq", bad); err == nil {
			t.Fatalf("accepted conflicting restart %+v", bad)
		}
	}
	if _, err := InitAttempt(repo, "curl", restart); err == nil {
		t.Fatal("wrong tool resumed")
	}
	if _, err := InitAttempt(repo, "jq", o); err == nil {
		t.Fatal("overwrote duplicate attempt")
	}
	if after := treeInit(t, filepath.Dir(repo)); !reflect.DeepEqual(before, after) {
		t.Fatal("refusal changed files")
	}
}

func TestInitCollisionsAndOfflinePreflight(t *testing.T) {
	for _, scenario := range []string{"provider", "registered", "alias", "mode", "input", "pin", "jobs", "source", "progress", "workspace", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			repo, o := initFixture(t, "jq", "jq")
			tool := "jq"
			switch scenario {
			case "provider":
				tool = "qpdf"
				o.Input = "/absent"
			case "registered":
				putInit(t, filepath.Join(repo, "providers/other/manifest.toml"), "[[commands]]\npath='jq inspect'\n")
			case "alias":
				file := filepath.Join(repo, "docs/tool-graph/graph.toml")
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				putInit(t, file, string(data)+"[tool.other]\nkind='cli'\naliases=['jq']\n")
			case "mode":
				o.Mode = ""
			case "input":
				o.Input = "/absent"
			case "pin":
				o.SelectionSHA256 = strings.Repeat("a", 64)
			case "jobs":
				o.Jobs = "all"
			case "source":
				putInit(t, filepath.Join(o.Input, "source.txt"), "changed")
			case "progress":
				putInit(t, filepath.Join(o.Input, "progress.toml"), "owner=42\n")
			case "workspace":
				putInit(t, filepath.Join(o.Workspace, "sentinel"), "existing")
			case "symlink":
				link := filepath.Join(filepath.Dir(o.Workspace), "alias")
				if err := os.Symlink(filepath.Dir(o.Workspace), link); err != nil {
					t.Fatal(err)
				}
				o.Workspace = filepath.Join(link, o.ID)
			}
			// A symlink is checked directly rather than read recursively in the file snapshot.
			snapshot := treeInit(t, repo)
			if _, err := InitAttempt(repo, tool, o); err == nil {
				t.Fatal("accepted invalid preflight")
			}
			if !reflect.DeepEqual(snapshot, treeInit(t, repo)) {
				t.Fatal("preflight changed checkout")
			}
			if scenario != "workspace" {
				if _, err := os.Lstat(o.Workspace); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("created workspace before rejection: %v", err)
				}
			}
		})
	}
}

func TestInitModesAliasesAndParallelAttempts(t *testing.T) {
	actualRepo := filepath.Join("..", "..", "..")
	for name, exe := range map[string]string{"handbrake": "HandBrakeCLI", "autoeditor": "auto-editor"} {
		for _, alias := range []string{name, exe} {
			id, registered, err := resolveTool(actualRepo, alias)
			if err != nil || !registered || id.PublicName != name || id.Executable != exe {
				t.Fatalf("registered alias %s: %+v %v", alias, id, err)
			}
		}
	}
	for _, item := range []struct{ request, name, exe string }{{"jq", "jq", "jq"}, {"rg", "rg", "rg"}, {"ripgrep-all", "ripgrep-all", "rga"}, {"curl", "curl", "curl"}, {"magick", "imagemagick", "magick"}, {"ImageMagick", "imagemagick", "magick"}, {"qpdf", "qpdf", "qpdf"}, {"ghostscript", "ghostscript", "gs"}, {"gs", "ghostscript", "gs"}, {"librsvg", "librsvg", "rsvg-convert"}, {"rsvg-convert", "librsvg", "rsvg-convert"}, {"libheif", "libheif", "heif-dec"}, {"heif-dec", "libheif", "heif-dec"}, {"mupdf-tools", "mupdftools", "mutool"}, {"mutool", "mupdftools", "mutool"}, {"zbar", "zbar", "zbarimg"}, {"zbarimg", "zbar", "zbarimg"}} {
		identity, _, err := resolveTool(actualRepo, item.request)
		if err != nil || identity.PublicName != item.name || identity.Executable != item.exe {
			t.Fatalf("alias %s: %+v %v", item.request, identity, err)
		}
	}
	repo, o := initFixture(t, "qpdf", "qpdf")
	for _, mode := range []string{"extend", "refresh"} {
		o.Mode = mode
		o.ID = "trial-" + mode
		o.Workspace = filepath.Join(filepath.Dir(o.Workspace), o.ID)
		a, err := InitAttempt(repo, "qpdf", o)
		if err != nil {
			t.Fatal(err)
		}
		if a.Record.Mode != mode {
			t.Fatal("lost mode")
		}
	}
	repo, o = initFixture(t, "jq", "jq")
	a, err := InitAttempt(repo, "jq", o)
	if err != nil {
		t.Fatal(err)
	}
	o.ID = "trial-b"
	o.Workspace = filepath.Join(filepath.Dir(o.Workspace), o.ID)
	b, err := InitAttempt(repo, "jq", o)
	if err != nil {
		t.Fatal(err)
	}
	if a.Record.Target == b.Record.Target {
		t.Fatal("parallel targets overlap")
	}
	if err := a.Workspace.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAttempt(b.Record.Workspace, "jq"); err != nil {
		t.Fatal(err)
	}
}
