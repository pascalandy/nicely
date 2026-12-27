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

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok {
					checkEnv(pass, key, n.Value)
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if field, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && i < len(n.Rhs) {
						checkEnv(pass, field.Sel, n.Rhs[i])
					}
				}
			case *ast.CallExpr:
				checkPath(pass, n)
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

func checkEnv(pass *analysis.Pass, key *ast.Ident, value ast.Expr) {
	if key.Name != "Env" {
		return
	}
	field, ok := pass.TypesInfo.Uses[key].(*types.Var)
	if !ok || !field.IsField() || field.Pkg() == nil {
		return
	}
	switch field.Pkg().Path() {
	case "os/exec", "github.com/pascalandy/nicely/sdk/runner":
		switch called(pass, value) {
		case "os.Environ", "syscall.Environ":
			pass.Reportf(value.Pos(), "raw child environment: filter the caller with runner.Environ")
		}
	}
}

func checkPath(pass *analysis.Pass, call *ast.CallExpr) {
	if len(call.Args) == 0 {
		return
	}
	arg := ast.Unparen(call.Args[0])
	switch called(pass, call) {
	case "os.Stat", "os.Lstat", "os.Open", "os.OpenFile", "os.ReadFile", "os.ReadDir", "path/filepath.Split", "path/filepath.EvalSymlinks":
		if called(pass, arg) == "path/filepath.Clean" {
			pass.Reportf(arg.Pos(), "cleaning before lookup can change link/..: keep the original path")
		}
	case "path/filepath.Walk", "path/filepath.WalkDir":
		if add, ok := arg.(*ast.BinaryExpr); ok && add.Op == token.ADD {
			if suffix := pass.TypesInfo.Types[add.Y].Value; suffix != nil && suffix.ExactString() == `"/"` {
				pass.Reportf(arg.Pos(), "walk cleans child paths despite the trailing slash: descend with os.ReadDir and preserve the prefix")
			}
		}
	}
}
