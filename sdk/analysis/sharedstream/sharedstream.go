// Package sharedstream refuses two different writers that send both streams
// of one child process to the same destination, as Analyzers in contract.md
// defines. os/exec copies each stream in a goroutine of its own unless both
// fields hold the same writer, and sdk/runner does the same. Two writers that
// share a bytes.Buffer then write it at once, and the buffer panics, as #564
// found in sdk/providerrepo/signoff_replay.go.
//
// The rule tracks exec.Cmd and runner.Program values within one function.
// It checks streams when a child runs, passes to a child call, or returns.
// It resets on reassignment, separates shadowed names, and joins branches by
// intersection, so streams fixed before use or set on separate paths pass.
// A destination is a variable, a field, or the operand of &, reached
// directly or through io.MultiWriter. *os.File, io.Discard, and nil are safe
// and skipped. The rule follows no writer variable, so
// `w := io.MultiWriter(&b, log)` then `Stdout: w, Stderr: &b` passes.
package sharedstream

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports two different writers of one child that share a
// destination.
var Analyzer = &analysis.Analyzer{
	Name: "sharedstream",
	Doc:  "refuse two different Stdout and Stderr writers of one child process that share a destination",
	Run:  run,
}

const runnerPath = "github.com/pascalandy/nicely/sdk/runner"

// objKey identifies a variable or one field of a variable by its type-checked
// object, so shadowed names never collide.
type objKey struct {
	base  types.Object
	field types.Object
}

// streamState holds the Stdout and Stderr expressions currently live on one
// child value.
type streamState struct {
	out ast.Expr
	err ast.Expr
}

// dest names one concrete writer destination reached by a stream expression.
type dest struct {
	key  objKey
	name string
}

func run(pass *analysis.Pass) (any, error) {
	w := &walker{pass: pass, reported: map[token.Pos]bool{}}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if gd, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gd.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, val := range vs.Values {
							if lit, ok := childLit(pass, val); ok {
								w.check(litStreams(lit))
							}
						}
					}
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.FuncDecl:
				if node.Body != nil {
					w.walkBlock(node.Body.List, map[objKey]streamState{})
				}
			case *ast.FuncLit:
				w.walkBlock(node.Body.List, map[objKey]streamState{})
			}
			return true
		})
	}
	return nil, nil
}

// check reports the Stderr writer when it differs from the Stdout writer and
// both reach a destination that is not safe for concurrent use.
func (w *walker) check(st streamState) {
	if st.out == nil || st.err == nil || sameValue(w.pass, st.out, st.err) {
		return
	}
	if w.reported[st.err.Pos()] {
		return
	}
	theirs := destinations(w.pass, st.err)
	for _, mine := range destinations(w.pass, st.out) {
		for _, other := range theirs {
			if sameDest(mine, other) {
				w.reported[st.err.Pos()] = true
				w.pass.Reportf(st.err.Pos(), "Stdout and Stderr reach %s through two writers, which two goroutines write at once; give both streams one writer value, as os/exec and sdk/runner serialize only that", mine.name)
				return
			}
		}
	}
}

func sameDest(a, b dest) bool {
	if a.key != (objKey{}) {
		return a.key == b.key
	}
	return b.key == (objKey{}) && a.name == b.name
}

// destinations lists the writers that value writes to, skipping *os.File,
// io.Discard, and nil.
func destinations(pass *analysis.Pass, value ast.Expr) []dest {
	switch value := ast.Unparen(value).(type) {
	case *ast.CallExpr:
		if !isMultiWriter(pass, value.Fun) {
			return nil
		}
		var all []dest
		for _, arg := range value.Args {
			all = append(all, destinations(pass, arg)...)
		}
		return all
	case *ast.UnaryExpr:
		return destinations(pass, value.X)
	case *ast.Ident, *ast.SelectorExpr:
		if isSafeWriter(pass, value) {
			return nil
		}
		key, _ := keyOf(pass, value)
		return []dest{{key: key, name: types.ExprString(value)}}
	}
	return nil
}

// sameValue reports whether a and b name the same writer value: the same
// variable or field, or its address. Two calls are two values, even with the
// same text, as io.MultiWriter(&b, log) twice is.
func sameValue(pass *analysis.Pass, a, b ast.Expr) bool {
	a, b = ast.Unparen(a), ast.Unparen(b)
	if x, ok := a.(*ast.UnaryExpr); ok {
		y, ok := b.(*ast.UnaryExpr)
		if !ok || x.Op != y.Op {
			return false
		}
		a, b = ast.Unparen(x.X), ast.Unparen(y.X)
	}
	if ka, oka := keyOf(pass, a); oka {
		kb, _ := keyOf(pass, b)
		return ka == kb
	}
	if _, ok := a.(*ast.SelectorExpr); ok {
		if _, ok := b.(*ast.SelectorExpr); ok {
			return types.ExprString(a) == types.ExprString(b)
		}
	}
	return false
}

func keyOf(pass *analysis.Pass, expr ast.Expr) (objKey, bool) {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if obj := pass.TypesInfo.ObjectOf(e); obj != nil {
			return objKey{base: obj}, true
		}
	case *ast.SelectorExpr:
		if x, ok := ast.Unparen(e.X).(*ast.Ident); ok {
			base, field := pass.TypesInfo.ObjectOf(x), pass.TypesInfo.ObjectOf(e.Sel)
			if base == nil || field == nil {
				return objKey{}, false
			}
			if _, isPkg := base.(*types.PkgName); isPkg {
				return objKey{base: field}, true
			}
			return objKey{base: base, field: field}, true
		}
	}
	return objKey{}, false
}

func isStream(name string) bool { return name == "Stdout" || name == "Stderr" }

// isChild reports whether t, or what it points to, is exec.Cmd or
// runner.Program.
func isChild(t types.Type) bool {
	return isExecCmd(t) || isRunnerProgram(t)
}

func isExecCmd(t types.Type) bool { return namedType(t, "os/exec", "Cmd") }

func isRunnerProgram(t types.Type) bool { return namedType(t, runnerPath, "Program") }

func namedType(t types.Type, pkgPath, name string) bool {
	if t == nil {
		return false
	}
	if pointer, ok := t.(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
}

// isSafeWriter reports whether value is nil, *os.File, or io.Discard, all of
// which are safe when both streams reach them.
func isSafeWriter(pass *analysis.Pass, value ast.Expr) bool {
	if isFile(pass.TypesInfo.TypeOf(value)) || isDiscard(pass, value) {
		return true
	}
	if id, ok := value.(*ast.Ident); ok {
		_, isNil := pass.TypesInfo.ObjectOf(id).(*types.Nil)
		return isNil
	}
	return false
}

// isFile reports whether t is *os.File, whose methods are safe for
// concurrent use.
func isFile(t types.Type) bool {
	pointer, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(pointer.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "os" && named.Obj().Name() == "File"
}

func isDiscard(pass *analysis.Pass, value ast.Expr) bool {
	var id *ast.Ident
	switch e := ast.Unparen(value).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return false
	}
	obj := pass.TypesInfo.ObjectOf(id)
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "io" && obj.Name() == "Discard"
}

func isMultiWriter(pass *analysis.Pass, fun ast.Expr) bool {
	selector, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	object := pass.TypesInfo.ObjectOf(selector.Sel)
	return object != nil && object.Pkg() != nil && object.Pkg().Path() == "io" && object.Name() == "MultiWriter"
}

func childLit(pass *analysis.Pass, expr ast.Expr) (*ast.CompositeLit, bool) {
	lit, ok := stripAddr(expr).(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	if !isChild(pass.TypesInfo.TypeOf(lit)) {
		return nil, false
	}
	return lit, true
}

func stripAddr(expr ast.Expr) ast.Expr {
	e := ast.Unparen(expr)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		return ast.Unparen(u.X)
	}
	return e
}

func litStreams(lit *ast.CompositeLit) streamState {
	var st streamState
	for _, element := range lit.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := pair.Key.(*ast.Ident); ok {
				switch key.Name {
				case "Stdout":
					st.out = pair.Value
				case "Stderr":
					st.err = pair.Value
				}
			}
		}
	}
	return st
}

func isExecCall(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	switch sel.Sel.Name {
	case "Run", "Start", "Output", "CombinedOutput":
		return isExecCmd(pass.TypesInfo.TypeOf(sel.X))
	}
	return false
}

func callSignature(pass *analysis.Pass, fun ast.Expr) *types.Signature {
	if t := pass.TypesInfo.TypeOf(fun); t != nil {
		sig, _ := t.Underlying().(*types.Signature)
		return sig
	}
	return nil
}

func paramTypeAt(params *types.Tuple, variadic bool, i int) types.Type {
	n := params.Len()
	if n == 0 {
		return nil
	}
	if variadic && i >= n-1 {
		if slice, ok := params.At(n - 1).Type().(*types.Slice); ok {
			return slice.Elem()
		}
	}
	if i < n {
		return params.At(i).Type()
	}
	return nil
}
