package catalogtext

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

type sinkFlowCtx struct {
	fn         *types.Func
	params     []*types.Var
	paramIndex map[types.Object]int
	varBits    map[types.Object]uint64
	mapValBits map[types.Object]uint64
}

// propagateSinks identifies parameters of package-local functions that flow into
// display sinks so callers are checked as well as the wrapper body.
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
				ctx := st.newSinkFlowCtx(fnObj, params, fn.Body)
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch node := n.(type) {
					case *ast.CompositeLit:
						if st.propagateCompositeSinks(ctx, node) {
							changed = true
						}
					case *ast.AssignStmt:
						if len(node.Lhs) == len(node.Rhs) {
							for i, lhs := range node.Lhs {
								if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok {
									if kind := fieldSinkKind(st.pass.TypesInfo.TypeOf(sel.X), sel.Sel.Name); kind != SinkNone {
										if st.markParamSink(ctx, node.Rhs[i], kind) {
											changed = true
										}
									}
								}
							}
						}
					case *ast.CallExpr:
						if st.propagateCallSinks(ctx, node) {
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

func (st *state) newSinkFlowCtx(fn *types.Func, params []*types.Var, body *ast.BlockStmt) *sinkFlowCtx {
	ctx := &sinkFlowCtx{
		fn:         fn,
		params:     params,
		paramIndex: make(map[types.Object]int, len(params)),
		varBits:    make(map[types.Object]uint64, len(params)),
		mapValBits: map[types.Object]uint64{},
	}
	for i, p := range params {
		ctx.paramIndex[p] = i
		if i < 64 {
			ctx.varBits[p] = 1 << uint(i)
		}
	}
	for range 4 {
		changed := false
		ast.Inspect(body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ValueSpec:
				for i, val := range node.Values {
					if i >= len(node.Names) {
						continue
					}
					obj := st.pass.TypesInfo.Defs[node.Names[i]]
					if st.mergeParamBits(obj, val, ctx) {
						changed = true
					}
				}
			case *ast.AssignStmt:
				if len(node.Lhs) != len(node.Rhs) {
					return true
				}
				for i, lhs := range node.Lhs {
					rhs := node.Rhs[i]
					switch t := ast.Unparen(lhs).(type) {
					case *ast.Ident:
						if st.mergeParamBits(st.pass.TypesInfo.ObjectOf(t), rhs, ctx) {
							changed = true
						}
					case *ast.IndexExpr:
						if obj := identOf(st.pass, t.X); obj != nil {
							bits := st.exprParamBits(rhs, ctx.varBits)
							if ctx.mapValBits[obj]|bits != ctx.mapValBits[obj] {
								ctx.mapValBits[obj] |= bits
								changed = true
							}
						}
					}
				}
			case *ast.CallExpr:
				if fn := calledFunc(st.pass, node); isPkgFunc(fn, "maps", "Copy") && len(node.Args) == 2 {
					if dst := identOf(st.pass, node.Args[0]); dst != nil {
						bits := st.mapExprValBits(node.Args[1], ctx)
						if ctx.mapValBits[dst]|bits != ctx.mapValBits[dst] {
							ctx.mapValBits[dst] |= bits
							changed = true
						}
					}
				}
			}
			return true
		})
		if !changed {
			break
		}
	}
	return ctx
}

func (st *state) mergeParamBits(obj types.Object, rhs ast.Expr, ctx *sinkFlowCtx) bool {
	if obj == nil {
		return false
	}
	changed := false
	if bits := st.exprParamBits(rhs, ctx.varBits); ctx.varBits[obj]|bits != ctx.varBits[obj] {
		ctx.varBits[obj] |= bits
		changed = true
	}
	if bits := st.mapExprValBits(rhs, ctx); ctx.mapValBits[obj]|bits != ctx.mapValBits[obj] {
		ctx.mapValBits[obj] |= bits
		changed = true
	}
	return changed
}

func (st *state) mapExprValBits(expr ast.Expr, ctx *sinkFlowCtx) uint64 {
	switch e := ast.Unparen(expr).(type) {
	case *ast.CompositeLit:
		var bits uint64
		for _, elt := range e.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				bits |= st.exprParamBits(kv.Value, ctx.varBits)
			}
		}
		return bits
	case *ast.Ident:
		if obj := st.pass.TypesInfo.ObjectOf(e); obj != nil {
			return ctx.mapValBits[obj]
		}
	}
	return 0
}

func (st *state) propagateCompositeSinks(ctx *sinkFlowCtx, lit *ast.CompositeLit) bool {
	typ := st.pass.TypesInfo.TypeOf(lit)
	if typ == nil {
		return false
	}
	changed := false
	stct, _ := typ.Underlying().(*types.Struct)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				if kind := fieldSinkKind(typ, key.Name); kind != SinkNone && st.markParamSink(ctx, kv.Value, kind) {
					changed = true
				}
			}
		} else if stct != nil && i < stct.NumFields() {
			if kind := fieldSinkKind(typ, stct.Field(i).Name()); kind != SinkNone && st.markParamSink(ctx, elt, kind) {
				changed = true
			}
		}
	}
	return changed
}

func (st *state) propagateCallSinks(ctx *sinkFlowCtx, call *ast.CallExpr) bool {
	fn := calledFunc(st.pass, call)
	if isCobraCompDebug(fn) {
		return false
	}
	changed := false
	if idx, ok := isPrinterCall(fn); ok {
		for i := idx; i < len(call.Args); i++ {
			if st.markParamSink(ctx, call.Args[i], SinkTemplateData) {
				changed = true
			}
		}
		return changed
	}
	if isPkgFunc(fn, tuiPkg, "Checks") && len(call.Args) == 2 {
		return st.markParamSink(ctx, call.Args[1], SinkHumanText)
	}
	if isPkgFunc(fn, tuiPkg, "Problems") && len(call.Args) == 4 {
		return st.markParamSink(ctx, call.Args[3], SinkHumanText)
	}
	if isPkgFunc(fn, providerPkg, "PrintLine") && len(call.Args) == 2 {
		return st.markParamSink(ctx, call.Args[1], SinkHumanText)
	}
	if idx, ok := isPflagUsageCall(fn); ok && idx < len(call.Args) {
		return st.markParamSink(ctx, call.Args[idx], SinkHumanText)
	}
	if isPkgFunc(fn, "fmt", "Print") || isPkgFunc(fn, "fmt", "Println") || isPkgFunc(fn, "fmt", "Printf") {
		for _, arg := range call.Args {
			if st.markParamSink(ctx, arg, SinkHumanWrite) {
				changed = true
			}
		}
		return changed
	}
	if (isPkgFunc(fn, "fmt", "Fprint") || isPkgFunc(fn, "fmt", "Fprintln") || isPkgFunc(fn, "fmt", "Fprintf") || isPkgFunc(fn, "io", "WriteString")) && len(call.Args) >= 2 {
		if st.isHumanStream(call.Args[0]) {
			for _, arg := range call.Args[1:] {
				if st.markParamSink(ctx, arg, SinkHumanWrite) {
					changed = true
				}
			}
		}
		return changed
	}
	for idx, kind := range st.sinkParamsOf(fn) {
		if isVariadicParam(fn, idx) {
			for i := idx; i < len(call.Args); i++ {
				if st.markParamSink(ctx, call.Args[i], kind) {
					changed = true
				}
			}
		} else if idx < len(call.Args) && st.markParamSink(ctx, call.Args[idx], kind) {
			changed = true
		}
	}
	return changed
}

func (st *state) markParamSink(ctx *sinkFlowCtx, expr ast.Expr, kind SinkKind) bool {
	changed := false
	if obj := paramTarget(st.pass, expr); obj != nil && isSinkParamType(obj.Type(), kind) {
		if idx, ok := ctx.paramIndex[obj]; ok && st.recordFuncSink(ctx.fn, idx, kind) {
			changed = true
		}
	}
	if kind == SinkTemplateData {
		if bits := st.mapExprValBits(expr, ctx); bits != 0 {
			for i, p := range ctx.params {
				if i < 64 && bits&(1<<uint(i)) != 0 && isSinkParamType(p.Type(), SinkHumanWrite) {
					if st.recordFuncSink(ctx.fn, i, SinkHumanWrite) {
						changed = true
					}
				}
			}
		}
	}
	return changed
}

func (st *state) recordFuncSink(fn *types.Func, idx int, kind SinkKind) bool {
	if st.funcSinks[fn] == nil {
		st.funcSinks[fn] = map[int]SinkKind{}
	}
	cur := st.funcSinks[fn][idx]
	if cur == kind || (cur != SinkNone && sinkStrength(cur) >= sinkStrength(kind)) {
		return false
	}
	st.funcSinks[fn][idx] = kind
	return true
}

func sinkStrength(k SinkKind) int {
	switch k {
	case SinkHumanText:
		return 3
	case SinkHint:
		return 2
	case SinkHumanWrite, SinkTemplateData:
		return 1
	}
	return 0
}

// isSinkParamType reports whether a parameter can act as a display wrapper for kind.
// Error values are never sink parameters.
func isSinkParamType(t types.Type, kind SinkKind) bool {
	if t == nil || isErrorType(t) {
		return false
	}
	switch kind {
	case SinkTemplateData:
		if _, ok := t.Underlying().(*types.Map); ok {
			return true
		}
		if sl, ok := t.Underlying().(*types.Slice); ok {
			_, ok := sl.Elem().Underlying().(*types.Map)
			return ok
		}
		return false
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
