// Package markdownreader detects private Markdown scanners in repository checks.
package markdownreader

import (
	"go/ast"
	"go/constant"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{Name: "markdownreader", Doc: "use sdk/markdown for headings and fences in repository checks", Run: run}

func run(pass *analysis.Pass) (any, error) {
	const base = "github.com/pascalandy/nicely/"
	path := pass.Pkg.Path() + "/"
	if !strings.HasPrefix(path, base+"tools/cmd/") && !strings.HasPrefix(path, base+"sdk/providerrepo/") && !strings.HasPrefix(path, base+"internal/specdoc/") {
		return nil, nil
	}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch e := n.(type) {
			case *ast.CallExpr:
				fn := typeutil.StaticCallee(pass.TypesInfo, e)
				if fn == nil || fn.Pkg() == nil {
					return true
				}
				switch fn.FullName() {
				case "strings.HasPrefix", "strings.CutPrefix", "strings.TrimPrefix", "strings.TrimLeft":
					if len(e.Args) == 2 {
						marker(pass, e.Args[1], fn.Name())
					}
				case "regexp.MustCompile", "regexp.Compile", "regexp.MatchString":
					marker(pass, e.Args[0], "regexp")
				}
			case *ast.BinaryExpr:
				if e.Op == token.EQL || e.Op == token.NEQ {
					marker(pass, e.X, "equal")
					marker(pass, e.Y, "equal")
				}
			}
			return true
		})
	}
	return nil, nil
}

func marker(pass *analysis.Pass, expr ast.Expr, op string) {
	value := pass.TypesInfo.Types[expr].Value
	if value == nil || value.Kind() != constant.String {
		return
	}
	text := constant.StringVal(value)
	if op == "regexp" {
		text = strings.TrimPrefix(strings.TrimPrefix(text, "^"), "(")
		if strings.HasPrefix(text, "#{1,6}") || strings.HasPrefix(text, "##? ") {
			pass.Reportf(expr.Pos(), "read headings with sdk/markdown")
		}
		return
	}
	prefix := strings.TrimRight(text, " \t")
	heading := len(prefix) > 0 && len(prefix) <= 6 && prefix != text && strings.Trim(prefix, "#") == ""
	fence := len(text) >= 3 && (strings.Trim(text, "`") == "" || strings.Trim(text, "~") == "")
	if heading || fence || op == "TrimLeft" && text == "#" {
		pass.Reportf(expr.Pos(), "read headings and fences with sdk/markdown")
	}
}
