package main

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

type fileCommand struct {
	Path    string
	Effects *struct {
		UserWrites bool `toml:"user_writes"`
	}
	Args  []struct{ Name string }
	Flags []struct{ Name, Value string }
}

func TestFileCoverage(t *testing.T) {
	root := filepath.Join("..", "..", "..", "providers")
	dirs, err := os.ReadDir(root)
	if err != nil || len(dirs) == 0 {
		t.Fatalf("read providers: %v", err)
	}
	gaps := map[string]string{}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		folder := filepath.Join(root, dir.Name())
		var manifest struct{ Commands []fileCommand }
		if _, err := toml.DecodeFile(filepath.Join(folder, "manifest.toml"), &manifest); err != nil {
			t.Fatal(err)
		}
		if len(manifest.Commands) == 0 {
			t.Fatalf("%s: missing commands", folder)
		}
		covered := fileCases(t, folder)
		for _, cmd := range manifest.Commands {
			if cmd.Path == "" {
				t.Fatalf("%s: missing command path", folder)
			}
			if !strings.Contains(cmd.Path, " ") || covered[cmd.Path] {
				continue
			}
			if len(cmd.Args) == 0 && slices.ContainsFunc(manifest.Commands, func(other fileCommand) bool { return strings.HasPrefix(other.Path, cmd.Path+" ") }) {
				continue
			}
			if cmd.Effects == nil || cmd.Effects.UserWrites {
				gaps[cmd.Path] = "writer"
			} else if fileOperand(cmd) {
				gaps[cmd.Path] = "input"
			}
		}
	}
	check := func(reason string, groups map[string]string) {
		t.Helper()
		for provider, verbs := range groups {
			for verb := range strings.SplitSeq(verbs, ", ") {
				path := provider + " " + verb
				if gaps[path] != reason {
					t.Errorf("remove stale or duplicate file gap: %s", path)
				}
				delete(gaps, path)
			}
		}
	}
	check("input", missingInputs)
	check("writer", missingWritersAM)
	check("writer", missingWritersNZ)
	for path, reason := range gaps {
		t.Errorf("missing %s case for %s", reason, path)
	}
}

func fileOperand(c fileCommand) bool {
	file := func(name string) bool {
		for part := range strings.SplitSeq(name, "-") {
			switch part {
			case "path", "paths", "file", "files", "input", "inputs", "source", "sources", "directory", "dir", "folder", "archive", "database", "image", "photo", "video", "audio", "document", "pdf", "model", "logo", "config":
				return true
			}
		}
		return false
	}
	for _, a := range c.Args {
		if file(a.Name) {
			return true
		}
	}
	for _, f := range c.Flags {
		if f.Value != "" && (file(f.Value) || file(f.Name)) {
			return true
		}
	}
	return false
}

func fileCases(t *testing.T, folder string) map[string]bool {
	t.Helper()
	covered := map[string]bool{}
	for kind, helper := range map[string]string{"writer": "CompetingWriter", "damage": "DamagedFile", "linked": "LinkedOutput", "private": "PrivateOutput"} {
		name := kind + "_guard_test.go"
		ok, err := build.Default.MatchFile(folder, name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(folder, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
			return spec.Name == nil && spec.Path.Value == `"github.com/pascalandy/nicely/sdk/providertest"`
		}) {
			continue
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil || fn.Name.Name != "Test"+strings.ToUpper(kind[:1])+kind[1:]+"Guard" {
				continue
			}
			for _, stmt := range fn.Body.List {
				if _, ok := stmt.(*ast.ReturnStmt); ok {
					break
				}
				path := guardCommand(stmt, helper)
				if path != "" {
					covered[path] = true
				}
			}
		}
	}
	return covered
}

func guardCommand(stmt ast.Stmt, helper string) string {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return ""
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 5 {
		return ""
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != helper {
		return ""
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok || pkg.Name != "providertest" {
		return ""
	}
	lit, ok := call.Args[2].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	path, _ := strconv.Unquote(lit.Value)
	return path
}

func TestGuardDeclaration(t *testing.T) {
	folder := t.TempDir()
	source := `package demo
import "github.com/pascalandy/nicely/sdk/providertest"
func TestWriterGuard(t *testing.T) {
 if false { providertest.CompetingWriter(t, Provider, "demo hidden", "out", setup) }
 providertest.CompetingWriter(t, Provider, "demo run", "out", setup)
}
func example() { providertest.CompetingWriter(t, Provider, "demo unused", "out", setup) }
`
	write(t, filepath.Join(folder, "writer_guard_test.go"), source)
	got := fileCases(t, folder)
	if len(got) != 1 || !got["demo run"] {
		t.Fatalf("credited commands: %v", got)
	}
}
