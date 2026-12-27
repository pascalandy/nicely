// Run once from the root module so the offline checks use the same SDK as the providers.
package main

import (
	"encoding/json"
	"go/ast"
	"go/constant"
	"go/types"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

type provider struct {
	Commands map[string]bool
	Programs []string
	Names    map[string]string
}

func main() {
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadAllSyntax}, "./providers/...", "./testdata/programcheck")
	if err != nil {
		log.Fatal(err)
	}
	if packages.PrintErrors(pkgs) != 0 || len(pkgs) == 0 {
		log.Fatal("cannot load provider code")
	}
	catalog := map[string]*provider{}
	for _, pkg := range pkgs {
		rel, ok := strings.CutPrefix(pkg.PkgPath, "github.com/pascalandy/nicely/")
		parts := strings.Split(rel, "/")
		if !ok || len(parts) < 2 {
			log.Fatalf("unknown provider package %s", pkg.PkgPath)
		}
		dir := strings.Join(parts[:2], "/")
		p := catalog[dir]
		if p == nil {
			raw, err := os.ReadFile(filepath.Join(dir, "manifest.toml"))
			if err != nil {
				log.Fatal(err)
			}
			m, err := contract.ParseManifest(raw, parts[1])
			if err != nil {
				log.Fatalf("%s: %v", dir, err)
			}
			p = &provider{map[string]bool{}, m.Programs, map[string]string{}}
			for _, cmd := range m.Commands {
				p.Commands[strings.Join(cmd.Path, " ")] = m.Runs(cmd)
			}
			catalog[dir] = p
		}
		p.scan(pkg)
	}
	if err := json.NewEncoder(os.Stdout).Encode(catalog); err != nil {
		log.Fatal(err)
	}
}

func (p *provider) scan(pkg *packages.Package) {
	info := pkg.TypesInfo
	values := map[types.Object]ast.Expr{}
	changed := map[types.Object]bool{}
	var uses []ast.Expr
	for _, file := range pkg.Syntax {
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.ValueSpec:
				if len(n.Values) == len(n.Names) {
					for i, id := range n.Names {
						values[info.Defs[id]] = n.Values[i]
					}
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					switch x := ast.Unparen(lhs).(type) {
					case *ast.Ident:
						if obj := info.Defs[x]; obj != nil && len(n.Rhs) == len(n.Lhs) {
							values[obj] = n.Rhs[i]
						} else {
							changed[info.Uses[x]] = true
						}
					case *ast.SelectorExpr:
						if programField(info.Uses[x.Sel]) && len(n.Rhs) == len(n.Lhs) {
							uses = append(uses, n.Rhs[i])
						}
					}
				}
			case *ast.CompositeLit:
				typ := info.TypeOf(n)
				if ptr, ok := typ.(*types.Pointer); ok {
					typ = ptr.Elem()
				}
				st, ok := typ.Underlying().(*types.Struct)
				if !ok {
					continue
				}
				for i, item := range n.Elts {
					if kv, ok := item.(*ast.KeyValueExpr); ok {
						if programField(info.Uses[kv.Key.(*ast.Ident)]) {
							uses = append(uses, kv.Value)
						}
					} else if programField(st.Field(i)) {
						uses = append(uses, item)
					}
				}
			case *ast.CallExpr:
				fn := typeutil.StaticCallee(info, n)
				if fn == nil {
					continue
				}
				switch fn.FullName() {
				case "os/exec.LookPath", "os/exec.Command", "github.com/pascalandy/nicely/sdk/runner.Lookup":
					uses = append(uses, n.Args[0])
				case "os/exec.CommandContext", "github.com/pascalandy/nicely/sdk/runner.CheckProgram":
					if len(n.Args) > 1 {
						uses = append(uses, n.Args[1])
					}
				}
			}
		}
	}
	for _, expr := range uses {
		value := info.Types[expr].Value
		if id, ok := ast.Unparen(expr).(*ast.Ident); ok && value == nil {
			obj, variable := info.Uses[id].(*types.Var)
			if variable && !changed[obj] {
				value = info.Types[values[obj]].Value
			}
		}
		if value != nil && value.Kind() == constant.String {
			p.Names[constant.StringVal(value)] = pkg.Fset.Position(expr.Pos()).String()
		}
	}
}

func programField(obj types.Object) bool {
	field, ok := obj.(*types.Var)
	if !ok || !field.IsField() || field.Pkg() == nil {
		return false
	}
	const sdk = "github.com/pascalandy/nicely/sdk/"
	var name string
	switch field.Pkg().Path() {
	case sdk + "wrap":
		name = "Name"
	case sdk + "runner":
		name = "Path"
	default:
		return false
	}
	program := field.Pkg().Scope().Lookup("Program")
	want, _, _ := types.LookupFieldOrMethod(program.Type(), false, field.Pkg(), name)
	return field == want
}
