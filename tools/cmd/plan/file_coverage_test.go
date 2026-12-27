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
				continue
			}
			file, unknown := fileOperand(dir.Name(), cmd)
			if file {
				gaps[cmd.Path] = "input"
			}
			for _, name := range unknown {
				t.Errorf("%s: say in file_operands_test.go whether operand %q names a file", cmd.Path, name)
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
		if skips(file) {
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

// skips reports a skip anywhere in a guard file. A skipped guard passes without checking anything.
func skips(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Skip" || sel.Sel.Name == "Skipf" || sel.Sel.Name == "SkipNow") {
			found = true
		}
		return !found
	})
	return found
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
	for _, skip := range []string{`t.Skip("broken")`, `t.Skipf("broken")`, "t.SkipNow()"} {
		write(t, filepath.Join(folder, "writer_guard_test.go"), strings.Replace(source, " if false", " "+skip+"\n if false", 1))
		if got := fileCases(t, folder); len(got) != 0 {
			t.Errorf("%s: credited skipped commands: %v", skip, got)
		}
	}
}
