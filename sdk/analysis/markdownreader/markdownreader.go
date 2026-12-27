// Package markdownreader detects private Markdown scanners in repository checks.
package markdownreader

import (
	"go/ast"
	"go/constant"
	"go/token"
	"regexp"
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
		allowed := map[int]bool{}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if reason, ok := strings.CutPrefix(comment.Text, "// markdownreader:"); ok {
					reason, _, _ = strings.Cut(reason, "//")
					if strings.TrimSpace(reason) != "" {
						allowed[pass.Fset.PositionFor(comment.Pos(), false).Line] = true
					}
				}
			}
		}
		marker := func(expr ast.Expr, op string) {
			if allowed[pass.Fset.PositionFor(expr.Pos(), false).Line] {
				return
			}
			value := pass.TypesInfo.Types[expr].Value
			if value != nil && value.Kind() == constant.String && isMarker(constant.StringVal(value), op) {
				pass.Reportf(expr.Pos(), "read headings and fences with sdk/markdown")
			}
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
						marker(e.Args[1], fn.Name())
					}
				case "regexp.MustCompile", "regexp.Compile", "regexp.MatchString":
					marker(e.Args[0], "regexp")
				}
			case *ast.BinaryExpr:
				if e.Op == token.EQL || e.Op == token.NEQ {
					marker(e.X, "equal")
					marker(e.Y, "equal")
				}
			}
			return true
		})
	}
	return nil, nil
}

func isMarker(text, op string) bool {
	if op == "regexp" {
		return matchesMarker(text)
	}
	prefix := strings.TrimRight(text, " \t")
	heading := len(prefix) >= 2 && len(prefix) <= 6 && strings.Trim(prefix, "#") == ""
	fence := strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~")
	return heading || fence || op == "TrimLeft" && text == "#"
}

// Compare each example to its unmarked text so an ordinary word pattern stays legal.
func matchesMarker(pattern string) bool {
	re, err := regexp.Compile(pattern)
	if err != nil || re.MatchString("plain") {
		return false
	}
	for _, sample := range []string{"Title", "sh", "json", ""} {
		if re.MatchString(sample) {
			continue
		}
		for _, marker := range []string{"# ", "## ", "### ", "#### ", "##### ", "###### ", "```", "~~~"} {
			if re.MatchString(marker+sample) && !re.MatchString("plain "+sample) {
				return true
			}
		}
	}
	return false
}
