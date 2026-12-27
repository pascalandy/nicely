// Package boundary checks child environments and filesystem lookups.
package boundary

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Analyzer reports direct uses that leak the caller environment or change a path before lookup.
var Analyzer = &analysis.Analyzer{
	Name: "boundary",
	Doc:  "refuse raw child environments and lexical path cleaning before filesystem lookup",
	Run:  run,
}

const sdk = "github.com/pascalandy/nicely/sdk/"

// A child takes its environment directly or through the Env field of an options value.
type environmentInput struct {
	index   int
	options string
}

var childEnvironments = map[string]environmentInput{
	sdk + "runner.CheckProgram": {index: 3},
	sdk + "runner.Run":          {index: 1, options: sdk + "runner.Program"},
	sdk + "verification.Run":    {index: 0, options: sdk + "verification.Options"},
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		facts := collect(pass, file)
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok {
					facts.checkEnv(pass, key, n.Value)
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if field, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && i < len(n.Rhs) {
						facts.checkEnv(pass, field.Sel, n.Rhs[i])
					}
				}
			case *ast.CallExpr:
				facts.checkCall(pass, n)
			}
		}
	}
	return nil, nil
}

func called(pass *analysis.Pass, expr ast.Expr) string {
	if call, ok := ast.Unparen(expr).(*ast.CallExpr); ok {
		if fn := typeutil.StaticCallee(pass.TypesInfo, call); fn != nil {
			return fn.FullName()
		}
	}
	return ""
}

type facts struct {
	initial     map[types.Object]ast.Expr
	stat, split map[types.Object]bool
}

func object(pass *analysis.Pass, expr ast.Expr) types.Object {
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok {
		return pass.TypesInfo.ObjectOf(id)
	}
	return nil
}

func collect(pass *analysis.Pass, file *ast.File) facts {
	f := facts{map[types.Object]ast.Expr{}, map[types.Object]bool{}, map[types.Object]bool{}}
	for node := range ast.Preorder(file) {
		switch n := node.(type) {
		case *ast.CallExpr:
			if called(pass, n) == "os.Stat" {
				if obj := object(pass, n.Args[0]); obj != nil {
					f.stat[obj] = true
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				obj := object(pass, lhs)
				if obj == nil {
					continue
				}
				delete(f.initial, obj)
				delete(f.split, obj)
				if id, ok := lhs.(*ast.Ident); !ok || pass.TypesInfo.Defs[id] == nil {
					continue
				}
				if len(n.Rhs) == len(n.Lhs) {
					f.initial[obj] = n.Rhs[i]
				}
				if i == 0 && called(pass, n.Rhs[0]) == "path/filepath.Split" {
					f.split[obj] = true
				}
			}
		case *ast.ValueSpec:
			if len(n.Names) == len(n.Values) {
				for i, id := range n.Names {
					if obj := pass.TypesInfo.Defs[id]; obj != nil && obj.Parent() != pass.Pkg.Scope() {
						f.initial[obj] = n.Values[i]
					}
				}
			}
		}
	}
	return f
}

func (f facts) resolve(pass *analysis.Pass, expr ast.Expr) ast.Expr {
	for {
		init := f.initial[object(pass, expr)]
		if init == nil {
			return ast.Unparen(expr)
		}
		expr = init
	}
}

func (f facts) raw(pass *analysis.Pass, expr ast.Expr) bool {
	expr = f.resolve(pass, expr)
	switch called(pass, expr) {
	case "os.Environ", "syscall.Environ":
		return true
	}
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := object(pass, call.Fun).(*types.Builtin)
	if !ok || fn.Name() != "append" {
		return false
	}
	return f.raw(pass, call.Args[0]) || call.Ellipsis.IsValid() && f.raw(pass, call.Args[1])
}

func (f facts) checkEnv(pass *analysis.Pass, key *ast.Ident, value ast.Expr) {
	if key.Name != "Env" {
		return
	}
	field, ok := pass.TypesInfo.Uses[key].(*types.Var)
	if !ok || !field.IsField() || field.Pkg() == nil {
		return
	}
	if field.Pkg().Path() == "os/exec" {
		f.checkRaw(pass, value)
		return
	}
	for _, input := range childEnvironments {
		name, ok := strings.CutPrefix(input.options, field.Pkg().Path()+".")
		if !ok {
			continue
		}
		typ := field.Pkg().Scope().Lookup(name)
		if typ == nil {
			continue
		}
		if env, _, _ := types.LookupFieldOrMethod(typ.Type(), false, field.Pkg(), "Env"); env == field {
			f.checkRaw(pass, value)
			return
		}
	}
}

func (f facts) checkRaw(pass *analysis.Pass, value ast.Expr) {
	if f.raw(pass, value) {
		pass.Reportf(value.Pos(), "raw child environment: filter the caller with runner.Environ")
	}
}

func (f facts) checkCall(pass *analysis.Pass, call *ast.CallExpr) {
	if len(call.Args) == 0 {
		return
	}
	name := called(pass, call)
	if input, ok := childEnvironments[name]; ok && input.options == "" && len(call.Args) > input.index {
		f.checkRaw(pass, call.Args[input.index])
	}
	switch name {
	case "os.ReadDir", "path/filepath.Split":
		arg := f.resolve(pass, call.Args[0])
		if called(pass, arg) != "path/filepath.Clean" {
			return
		}
		path := ast.Unparen(arg.(*ast.CallExpr).Args[0])
		if name == "os.ReadDir" {
			add, ok := path.(*ast.BinaryExpr)
			if !ok || add.Op != token.ADD || !f.split[object(pass, add.X)] {
				return
			}
			if suffix := pass.TypesInfo.Types[add.Y].Value; suffix == nil || suffix.ExactString() != `"."` {
				return
			}
		} else if !f.stat[object(pass, path)] {
			return
		}
		pass.Reportf(call.Args[0].Pos(), "cleaning before lookup can change link/..: keep the original path")
	case "path/filepath.Walk", "path/filepath.WalkDir":
		arg := ast.Unparen(call.Args[0])
		if add, ok := arg.(*ast.BinaryExpr); ok && add.Op == token.ADD {
			if suffix := pass.TypesInfo.Types[add.Y].Value; suffix != nil && suffix.ExactString() == `"/"` {
				pass.Reportf(arg.Pos(), "walk cleans child paths despite the trailing slash: descend with os.ReadDir and preserve the prefix")
			}
		}
	}
}
