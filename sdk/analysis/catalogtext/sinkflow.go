package catalogtext

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// propagateSinks identifies parameters of package-local functions that flow into
// display sinks so callers are checked instead of the wrapper body.
func (st *state) propagateSinks() {
	for range 8 {
		changed := false
		for _, file := range st.files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				fnObj, ok := st.pass.TypesInfo.Defs[fn.Name].(*types.Func)
				if !ok || isOutsideErrorCall(fnObj) {
					continue
				}
				params := st.funcParams[fnObj]
				if len(params) == 0 {
					continue
				}
				paramIndex := map[types.Object]int{}
				for i, p := range params {
					paramIndex[p] = i
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch node := n.(type) {
					case *ast.CompositeLit:
						if st.propagateCompositeSinks(fnObj, node, paramIndex) {
							changed = true
						}
					case *ast.AssignStmt:
						if len(node.Lhs) == len(node.Rhs) {
							for i, lhs := range node.Lhs {
								if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok {
									if kind := fieldSinkKind(st.pass.TypesInfo.TypeOf(sel.X), sel.Sel.Name); kind != SinkNone {
										if st.markParamSink(fnObj, node.Rhs[i], kind, paramIndex) {
											changed = true
										}
									}
								}
							}
						}
					case *ast.CallExpr:
						if st.propagateCallSinks(fnObj, node, paramIndex) {
							changed = true
						}
					}
					return true
				})
			}
		}
		if !changed {
			break
		}
	}
}

func (st *state) propagateCompositeSinks(fnObj *types.Func, lit *ast.CompositeLit, paramIndex map[types.Object]int) bool {
	typ := st.pass.TypesInfo.TypeOf(lit)
	if typ == nil {
		return false
	}
	changed := false
	stct, _ := typ.Underlying().(*types.Struct)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				if kind := fieldSinkKind(typ, key.Name); kind != SinkNone && st.markParamSink(fnObj, kv.Value, kind, paramIndex) {
					changed = true
				}
			}
		} else if stct != nil && i < stct.NumFields() {
			if kind := fieldSinkKind(typ, stct.Field(i).Name()); kind != SinkNone && st.markParamSink(fnObj, elt, kind, paramIndex) {
				changed = true
			}
		}
	}
	return changed
}

func (st *state) propagateCallSinks(enclosing *types.Func, call *ast.CallExpr, paramIndex map[types.Object]int) bool {
	fn := calledFunc(st.pass, call)
	if isCobraCompDebug(fn) {
		return false
	}
	changed := false
	if idx, ok := isPrinterCall(fn); ok && idx < len(call.Args) {
		return st.markParamSink(enclosing, call.Args[idx], SinkTemplateData, paramIndex)
	}
	if isPkgFunc(fn, tuiPkg, "Checks") && len(call.Args) == 2 {
		return st.markParamSink(enclosing, call.Args[1], SinkHumanText, paramIndex)
	}
	if isPkgFunc(fn, tuiPkg, "Problems") && len(call.Args) == 4 {
		return st.markParamSink(enclosing, call.Args[3], SinkHumanText, paramIndex)
	}
	if isPkgFunc(fn, providerPkg, "PrintLine") && len(call.Args) == 2 {
		return st.markParamSink(enclosing, call.Args[1], SinkHumanText, paramIndex)
	}
	if idx, ok := isPflagUsageCall(fn); ok && idx < len(call.Args) {
		return st.markParamSink(enclosing, call.Args[idx], SinkHumanText, paramIndex)
	}
	if isPkgFunc(fn, "fmt", "Print") || isPkgFunc(fn, "fmt", "Println") || isPkgFunc(fn, "fmt", "Printf") {
		for _, arg := range call.Args {
			if st.markParamSink(enclosing, arg, SinkHumanWrite, paramIndex) {
				changed = true
			}
		}
		return changed
	}
	if (isPkgFunc(fn, "fmt", "Fprint") || isPkgFunc(fn, "fmt", "Fprintln") || isPkgFunc(fn, "fmt", "Fprintf") || isPkgFunc(fn, "io", "WriteString")) && len(call.Args) >= 2 {
		if isHumanStream(st.pass, call.Args[0], st.humanVars) {
			for _, arg := range call.Args[1:] {
				if st.markParamSink(enclosing, arg, SinkHumanWrite, paramIndex) {
					changed = true
				}
			}
		}
		return changed
	}
	for idx, kind := range st.sinkParamsOf(fn) {
		if idx < len(call.Args) && st.markParamSink(enclosing, call.Args[idx], kind, paramIndex) {
			changed = true
		}
	}
	return changed
}

func (st *state) markParamSink(fn *types.Func, expr ast.Expr, kind SinkKind, paramIndex map[types.Object]int) bool {
	obj := paramTarget(st.pass, expr)
	if obj == nil || !isSinkParamType(obj.Type(), kind) {
		return false
	}
	idx, ok := paramIndex[obj]
	if !ok {
		return false
	}
	if st.funcSinks[fn] == nil {
		st.funcSinks[fn] = map[int]SinkKind{}
	}
	if st.funcSinks[fn][idx] == SinkNone {
		st.funcSinks[fn][idx] = kind
		return true
	}
	return false
}

// isSinkParamType reports whether a parameter can act as a display wrapper for kind.
// Error values are never sink parameters.
func isSinkParamType(t types.Type, kind SinkKind) bool {
	if t == nil || isErrorType(t) {
		return false
	}
	switch kind {
	case SinkTemplateData:
		_, ok := t.Underlying().(*types.Map)
		return ok
	default:
		switch u := t.Underlying().(type) {
		case *types.Basic:
			return u.Kind() == types.String
		case *types.Slice:
			if b, ok := u.Elem().Underlying().(*types.Basic); ok {
				return b.Kind() == types.Byte || b.Kind() == types.String
			}
		}
		return false
	}
}

// paramTarget returns the underlying parameter object when expr passes a parameter directly.
func paramTarget(pass *analysis.Pass, expr ast.Expr) types.Object {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return pass.TypesInfo.ObjectOf(e)
	case *ast.CallExpr:
		if fn := calledFunc(pass, e); isStringPassThrough(fn) && len(e.Args) == 1 {
			return paramTarget(pass, e.Args[0])
		}
	}
	return nil
}

func (st *state) sinkParamsOf(fn *types.Func) map[int]SinkKind {
	if fn == nil {
		return nil
	}
	if fn.Pkg() == st.pass.Pkg {
		return st.funcSinks[fn]
	}
	if fact := st.importFuncFact(fn); fact != nil && len(fact.SinkParams) > 0 {
		m := make(map[int]SinkKind, len(fact.SinkParams))
		for _, sp := range fact.SinkParams {
			m[sp.Index] = sp.Kind
		}
		return m
	}
	return nil
}
