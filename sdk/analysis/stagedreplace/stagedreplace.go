// Package stagedreplace guards direct replacement of user files.
package stagedreplace

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer requires checked publication or a reason for a direct rename.
var Analyzer = &analysis.Analyzer{Name: "stagedreplace", Doc: "guard provider renames that can replace a file", Run: run}

const unixPath = "golang.org/x/sys/unix"

func run(pass *analysis.Pass) (any, error) {
	const core = "github.com/pascalandy/nicely/"
	if pkg := pass.Pkg.Path(); strings.HasPrefix(pkg, core) && !strings.HasPrefix(pkg, core+"providers/") {
		return nil, nil
	}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		reasons := map[int]bool{}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if why, ok := strings.CutPrefix(comment.Text, "// stagedreplace:"); ok && strings.TrimSpace(why) != "" {
					reasons[pass.Fset.Position(comment.End()).Line+1] = true
				}
			}
		}
		exclusive := map[*ast.Ident]bool{}
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.CallExpr:
				id := identifier(n.Fun)
				if id != nil && len(n.Args) > 0 && noReplace(pass.TypesInfo, id, n.Args[len(n.Args)-1]) {
					exclusive[id] = true
				}
			case *ast.Ident:
				fn, ok := pass.TypesInfo.Uses[n].(*types.Func)
				if !ok || fn.Pkg() == nil || exclusive[n] || reasons[pass.Fset.Position(n.Pos()).Line] {
					continue
				}
				switch fn.Pkg().Path() {
				case "os", "syscall", unixPath:
					switch fn.Name() {
					case "Rename", "Renameat", "Renameat2", "RenamexNp", "RenameatxNp":
						pass.Reportf(n.Pos(), "unchecked rename: use platform.FileOutput or platform.PublishStaged, or explain the exception with // stagedreplace:")
					}
				}
			}
		}
	}
	return nil, nil
}

func identifier(expr ast.Expr) *ast.Ident {
	switch x := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		return x.Sel
	case *ast.Ident:
		return x
	}
	return nil
}

func noReplace(info *types.Info, fn *ast.Ident, flags ast.Expr) bool {
	target, ok := info.Uses[fn].(*types.Func)
	if !ok || target.Pkg() == nil || target.Pkg().Path() != unixPath {
		return false
	}
	var name string
	switch target.Name() {
	case "Renameat2":
		name = "RENAME_NOREPLACE"
	case "RenamexNp", "RenameatxNp":
		name = "RENAME_EXCL"
	default:
		return false
	}
	flag, ok := info.Uses[identifier(flags)].(*types.Const)
	expected, _ := target.Pkg().Scope().Lookup(name).(*types.Const)
	return ok && expected != nil && constant.Compare(flag.Val(), token.EQL, expected.Val())
}
