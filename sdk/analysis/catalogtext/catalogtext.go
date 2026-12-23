// Package catalogtext refuses hardcoded English prose and raw error strings
// that reach human display sinks in core, the SDK, and providers.
//
// The rule checks Problem fields, tui structs, Cobra text, human stream writes,
// and Printer.T/N template data. It also tracks struct fields across packages
// through analysis facts. Outside errors pass through i18n.OutsideError.
package catalogtext

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports hardcoded English text and raw err.Error() values reaching
// human-visible display sinks.
var Analyzer = &analysis.Analyzer{
	Name:      "catalogtext",
	Doc:       "refuse hardcoded English prose and unmarked err.Error() reaching display sinks",
	Run:       run,
	FactTypes: []analysis.Fact{(*FieldsFact)(nil), (*FuncFact)(nil)},
}

// exemptPrefixes are maintainer tools and analyzer packages outside the rule.
var exemptPrefixes = []string{
	"github.com/pascalandy/nicely/sdk/providerrepo",
	"github.com/pascalandy/nicely/sdk/providertest",
	"github.com/pascalandy/nicely/sdk/verification",
	"github.com/pascalandy/nicely/sdk/analysis",
	"github.com/pascalandy/nicely/tools",
}

type state struct {
	pass          *analysis.Pass
	files         []*ast.File
	varTaint      map[types.Object]Taint
	fieldTaint    map[fieldID]Taint
	funcRetTaint  map[*types.Func]Taint
	funcRetParams map[*types.Func]uint64
	funcFldParams map[*types.Func]map[fieldID]uint64
	funcSinks     map[*types.Func]map[int]SinkKind
	humanVars     map[types.Object]bool
	funcParams    map[*types.Func][]*types.Var
	importedF     map[*types.TypeName]*FieldsFact
	importedFn    map[*types.Func]*FuncFact
	reported      map[token.Pos]bool
}

func isExemptPkg(pass *analysis.Pass) bool {
	pkgPath := pass.Pkg.Path()
	// Skip standard library packages (outside dependencies).
	firstSeg, _, _ := strings.Cut(pkgPath, "/")
	if !strings.Contains(firstSeg, ".") {
		return true
	}
	// Skip third-party module dependencies outside Nicely itself.
	isNicely := pkgPath == "github.com/pascalandy/nicely" || strings.HasPrefix(pkgPath, "github.com/pascalandy/nicely/")
	if !isNicely && len(pass.Files) > 0 {
		fname := pass.Fset.File(pass.Files[0].Pos()).Name()
		if strings.Contains(fname, "/pkg/mod/") || strings.Contains(fname, "/vendor/") {
			return true
		}
	}
	if strings.Contains(pkgPath, "/testdata/") {
		return false
	}
	for _, prefix := range exemptPrefixes {
		if pkgPath == prefix || strings.HasPrefix(pkgPath, prefix+"/") {
			return true
		}
	}
	return false
}

func run(pass *analysis.Pass) (any, error) {
	if isExemptPkg(pass) {
		return nil, nil
	}
	var prodFiles []*ast.File
	for _, f := range pass.Files {
		if !strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go") {
			prodFiles = append(prodFiles, f)
		}
	}
	if len(prodFiles) == 0 {
		return nil, nil
	}
	st := &state{
		pass:          pass,
		files:         prodFiles,
		varTaint:      map[types.Object]Taint{},
		fieldTaint:    map[fieldID]Taint{},
		funcRetTaint:  map[*types.Func]Taint{},
		funcRetParams: map[*types.Func]uint64{},
		funcFldParams: map[*types.Func]map[fieldID]uint64{},
		funcSinks:     map[*types.Func]map[int]SinkKind{},
		humanVars:     map[types.Object]bool{},
		funcParams:    map[*types.Func][]*types.Var{},
		importedF:     map[*types.TypeName]*FieldsFact{},
		importedFn:    map[*types.Func]*FuncFact{},
		reported:      map[token.Pos]bool{},
	}
	st.collectDecls()
	st.collectParamFlows()
	st.propagateTaint()
	st.exportFieldFacts()
	st.propagateSinks()
	st.exportFuncFacts()
	st.checkSinks()
	return nil, nil
}

// collectDecls records local function parameters and human-stream writer variables.
func (st *state) collectDecls() {
	for _, file := range st.files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if obj, ok := st.pass.TypesInfo.Defs[fn.Name].(*types.Func); ok {
				if sig, ok := obj.Type().(*types.Signature); ok {
					params := make([]*types.Var, sig.Params().Len())
					for i := range sig.Params().Len() {
						p := sig.Params().At(i)
						params[i] = p
						if isWriterParam(p.Type()) {
							st.humanVars[p] = true
						}
					}
					st.funcParams[obj] = params
				}
			}
		}
		// Mark io.Writer parameters of function literals.
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || lit.Type.Params == nil {
				return true
			}
			for _, field := range lit.Type.Params.List {
				for _, name := range field.Names {
					if obj := st.pass.TypesInfo.Defs[name]; obj != nil && isWriterParam(obj.Type()) {
						st.humanVars[obj] = true
					}
				}
			}
			return true
		})
	}
	// Propagate local writer aliases such as `out := tui.Output(w, noColor)`.
	for range 4 {
		changed := false
		for _, file := range st.files {
			ast.Inspect(file, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != len(as.Rhs) {
					return true
				}
				for i, lhs := range as.Lhs {
					id, ok := ast.Unparen(lhs).(*ast.Ident)
					if !ok {
						continue
					}
					obj := st.pass.TypesInfo.ObjectOf(id)
					if obj == nil || st.humanVars[obj] {
						continue
					}
					if isHumanStream(st.pass, as.Rhs[i], st.humanVars) {
						st.humanVars[obj] = true
						changed = true
					}
				}
				return true
			})
		}
		if !changed {
			break
		}
	}
}

func isWriterParam(t types.Type) bool {
	if t == nil {
		return false
	}
	if tn := namedTypeObj(t); tn != nil && tn.Pkg() != nil {
		if tn.Pkg().Path() == "io" && tn.Name() == "Writer" {
			return true
		}
		if tn.Pkg().Path() == "os" && tn.Name() == "File" {
			return true
		}
		if tn.Pkg().Path() == commandPkg && tn.Name() == "Output" {
			return true
		}
	}
	return false
}

func (st *state) posString(pos token.Pos) string {
	p := st.pass.Fset.Position(pos)
	if idx := strings.LastIndex(p.Filename, "/"); idx >= 0 {
		return fmt.Sprintf("%s:%d", p.Filename[idx+1:], p.Line)
	}
	return fmt.Sprintf("%s:%d", p.Filename, p.Line)
}

func (st *state) report(pos token.Pos, format string, args ...any) {
	if st.reported[pos] {
		return
	}
	st.reported[pos] = true
	st.pass.Reportf(pos, format, args...)
}

func stripAddr(expr ast.Expr) ast.Expr {
	e := ast.Unparen(expr)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		return ast.Unparen(u.X)
	}
	return e
}

func identOf(pass *analysis.Pass, expr ast.Expr) types.Object {
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok {
		return pass.TypesInfo.ObjectOf(id)
	}
	return nil
}

func addrIdentOf(pass *analysis.Pass, expr ast.Expr) types.Object {
	return identOf(pass, stripAddr(expr))
}

func isBuilderType(t types.Type) bool {
	tn := namedTypeObj(t)
	return tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == "strings" && tn.Name() == "Builder"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
