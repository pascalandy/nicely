package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestReaderInventory pairs every use of markdown.Lines with a case in its own package.
func TestReaderInventory(t *testing.T) {
	const root = "../../.."
	cmd := exec.Command("git", "grep", "--untracked", "-l", "-z", "-E", "github.com/pascalandy/nicely/(sdk/markdown|internal/markdowntest)", "--", "*.go")
	cmd.Dir = root
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	readers, cases := map[string]bool{}, map[string]bool{}
	for _, name := range strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00") {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		inventory(t, filepath.Dir(name), file, readers, cases)
	}
	if len(readers) == 0 {
		t.Fatal("no Markdown readers")
	}
	for key := range readers {
		if !cases[key] {
			t.Errorf("%s needs a markdowntest.Cases entry", key)
		}
	}
	for key := range cases {
		if !readers[key] {
			t.Errorf("%s no longer reads Markdown", key)
		}
	}
}

func inventory(t *testing.T, dir string, file *ast.File, readers, cases map[string]bool) {
	imports := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if path != "github.com/pascalandy/nicely/sdk/markdown" && path != "github.com/pascalandy/nicely/internal/markdowntest" {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			t.Fatalf("%s: qualify Markdown imports", dir)
		}
		imports[name] = filepath.Base(path)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := node.X.(*ast.Ident); ok && imports[id.Name] == "markdown" && node.Sel.Name == "Lines" {
					readers[dir+"."+fn.Name.Name] = true
				}
			case *ast.CallExpr:
				call, ok := node.Fun.(*ast.SelectorExpr)
				if !ok || call.Sel.Name != "Check" || !strings.HasPrefix(fn.Name.Name, "Test") {
					break
				}
				list, ok := call.X.(*ast.CompositeLit)
				if !ok {
					break
				}
				typ, ok := list.Type.(*ast.SelectorExpr)
				if !ok || typ.Sel.Name != "Cases" {
					break
				}
				id, ok := typ.X.(*ast.Ident)
				if !ok || imports[id.Name] != "markdowntest" {
					break
				}
				for _, e := range list.Elts {
					kv, ok := e.(*ast.KeyValueExpr)
					if !ok {
						t.Fatal("missing reader name")
					}
					key, ok := kv.Key.(*ast.BasicLit)
					if !ok {
						t.Fatal("use a literal reader name")
					}
					name, err := strconv.Unquote(key.Value)
					if err != nil {
						t.Fatal(err)
					}
					cases[dir+"."+name] = true
				}
			}
			return true
		})
	}
}
