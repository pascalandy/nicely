package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
)

func TestProviderPrograms(t *testing.T) {
	const parent = "../../../providers"
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read providers: %v", err)
	}
	// These providers predate proof inventories or still need approved helper versions.
	baseline := map[string]string{
		"agent missing inventory.toml":        "original agent provider, outside distillation",
		"skill missing inventory.toml":        "bundled skill provider, outside distillation",
		"transcript missing inventory.toml":   "original transcript provider, outside distillation",
		"autoeditor inventory lacks yt-dlp":   "URL downloads need a pinned downloader",
		"editly inventory lacks ffmpeg":       "rendering needs a pinned encoder",
		"editly inventory lacks ffprobe":      "rendering needs a pinned media probe",
		"editly inventory lacks xvfb-run":     "headless rendering needs a pinned display launcher",
		"subliminal inventory lacks ffprobe":  "media inspection needs a pinned probe",
		"subliminal inventory lacks mkvmerge": "subtitle inspection needs a pinned Matroska tool",
		"taskwarrior inventory lacks git":     "Git sync needs a pinned Git executable",
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			t.Errorf("linked provider: %s", entry.Name())
		}
		if entry.IsDir() {
			name := entry.Name()
			dir := filepath.Join(parent, name)
			missing, err := programGaps(dir)
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			for _, gap := range missing {
				key := name + " " + gap
				if _, ok := baseline[key]; !ok {
					t.Error(key)
				}
				delete(baseline, key)
			}
		}
	}
	for key, reason := range baseline {
		t.Errorf("remove stale baseline %q (%s)", key, reason)
	}
}

func TestProgramDeclarations(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile("../../../providers/avifenc/inventory.toml")
	if err != nil {
		t.Fatal(err)
	}
	write("inventory.toml", string(data))
	write("progress.toml", "skill='"+strings.Repeat("a", 40)+"'\nwaves=[{id=1,chosen='all'}]\n[[jobs]]\nid='encode'\nsource='avifenc'\nclass='command'\nstatus='missing'\n")
	write("main.go", `package demo
import child "os/exec"
func run(){ child.LookPath("avifdec"); _ = "unrelated" }`)
	const manifest = "[programs.avifenc]\n[programs.avifdec]\n[[commands]]\nrequires = { bins = ['avifenc', 'avifdec'] }\n"
	for _, tc := range []struct{ text, want string }{
		{manifest, ""},
		{strings.ReplaceAll(manifest, "[programs.avifdec]", ""), "declare avifdec"},
		{strings.ReplaceAll(manifest, ", 'avifdec'", ""), "no command requires avifdec"},
		{manifest + "[programs.extra]\n", "inventory lacks extra"},
	} {
		write("manifest.toml", tc.text)
		gaps, err := programGaps(dir)
		if err != nil || (tc.want == "" && len(gaps) > 0) || !strings.Contains(strings.Join(gaps, " "), tc.want) {
			t.Errorf("%q: %v, %v", tc.want, gaps, err)
		}
	}
	write("main.go", "broken")
	if _, err := programGaps(dir); err == nil {
		t.Error("malformed source passed")
	}
}

func programGaps(dir string) ([]string, error) {
	var manifest struct {
		Programs map[string]struct{}
		Commands []struct {
			Path     string
			Effects  map[string]any
			Requires struct{ Bins []string }
		}
	}
	if _, err := toml.DecodeFile(filepath.Join(dir, "manifest.toml"), &manifest); err != nil {
		return nil, err
	}
	var gaps []string
	commands := map[string]bool{}
	required := map[string]bool{}
	for _, cmd := range manifest.Commands {
		commands[cmd.Path] = cmd.Effects != nil
		for _, name := range cmd.Requires.Bins {
			required[name] = true
		}
	}
	for name := range manifest.Programs {
		if !required[name] {
			gaps = append(gaps, "no command requires "+name)
		}
	}
	names, err := programNames(dir)
	if err != nil {
		return nil, err
	}
	for name, pos := range names {
		if _, ok := manifest.Programs[name]; !ok {
			gaps = append(gaps, fmt.Sprintf("%s: declare %s in manifest.toml", pos, name))
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "inventory.toml"))
	if os.IsNotExist(err) {
		return append(gaps, "missing inventory.toml"), nil
	}
	if err != nil {
		return nil, err
	}
	inv, ds := inventory.Decode("inventory.toml", data)
	if len(ds) != 0 {
		return nil, fmt.Errorf("inventory: %v", ds)
	}
	programs := inv.ProgramVersions()
	programs[inv.Tool.Executable] = inv.Tool.Version
	for name := range manifest.Programs {
		if _, ok := programs[name]; !ok {
			gaps = append(gaps, "inventory lacks "+name)
		}
	}
	for name := range programs {
		if _, ok := manifest.Programs[name]; !ok {
			gaps = append(gaps, "manifest lacks "+name)
		}
	}
	return gaps, commandJobs(dir, commands)
}

func programNames(dir string) (map[string]token.Position, error) {
	names := map[string]token.Position{}
	files := 0
	set := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files++
		file, err := parser.ParseFile(set, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		imports := map[string]string{}
		for _, imp := range file.Imports {
			pkg, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			name := filepath.Base(pkg)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			imports[name] = pkg
		}
		for node := range ast.Preorder(file) {
			if lit, ok := programName(node, imports).(*ast.BasicLit); ok && lit.Kind == token.STRING {
				name, err := strconv.Unquote(lit.Value)
				if err != nil {
					return err
				}
				names[name] = set.Position(lit.Pos())
			}
		}
		return nil
	})
	if err == nil && files == 0 {
		return nil, fmt.Errorf("no production Go files in %s", dir)
	}
	return names, err
}

func programName(node ast.Node, imports map[string]string) ast.Expr {
	qualified := func(expr ast.Expr) string {
		if sel, ok := expr.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				return imports[pkg.Name] + "." + sel.Sel.Name
			}
		}
		return ""
	}
	const sdk = "github.com/pascalandy/nicely/sdk/"
	switch n := node.(type) {
	case *ast.CallExpr:
		switch qualified(n.Fun) {
		case "os/exec.LookPath", "os/exec.Command":
			if len(n.Args) > 0 {
				return n.Args[0]
			}
		case "os/exec.CommandContext", sdk + "runner.CheckProgram":
			if len(n.Args) > 1 {
				return n.Args[1]
			}
		}
	case *ast.CompositeLit:
		field := ""
		switch qualified(n.Type) {
		case sdk + "wrap.Program":
			field = "Name"
		case sdk + "runner.Program":
			field = "Path"
		default:
			return nil
		}
		for _, elt := range n.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
					return kv.Value
				}
			}
		}
	}
	return nil
}
