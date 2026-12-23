package catalogtext

import (
	"go/ast"
	"go/token"
	"go/types"
)

// collectParamFlows computes which parameters of each local function flow
// to its return value or into a struct field.
func (st *state) collectParamFlows() {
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
				varBits := map[types.Object]uint64{}
				for i, p := range params {
					if i < 64 {
						varBits[p] = 1 << uint(i)
					}
				}
				if st.walkParamFlows(fn.Body, fnObj, varBits) {
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
}

func (st *state) walkParamFlows(body *ast.BlockStmt, fnObj *types.Func, varBits map[types.Object]uint64) bool {
	changed := false
	for range 4 {
		localChanged := false
		ast.Inspect(body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.AssignStmt:
				if len(node.Lhs) == len(node.Rhs) {
					for i, lhs := range node.Lhs {
						bits := st.exprParamBits(node.Rhs[i], varBits)
						if bits == 0 {
							continue
						}
						switch t := ast.Unparen(lhs).(type) {
						case *ast.Ident:
							if obj := st.pass.TypesInfo.ObjectOf(t); obj != nil && varBits[obj]|bits != varBits[obj] {
								varBits[obj] |= bits
								localChanged = true
							}
						case *ast.SelectorExpr:
							if fid, ok := st.selectorFieldID(t); ok && st.addFieldParamBits(fnObj, fid, bits) {
								changed = true
							}
						}
					}
				}
			case *ast.CompositeLit:
				if st.recordCompositeParamBits(fnObj, node, varBits) {
					changed = true
				}
			case *ast.ReturnStmt:
				for _, res := range node.Results {
					if bits := st.exprParamBits(res, varBits); bits != 0 && st.funcRetParams[fnObj]|bits != st.funcRetParams[fnObj] {
						st.funcRetParams[fnObj] |= bits
						changed = true
					}
				}
			}
			return true
		})
		if !localChanged {
			break
		}
	}
	return changed
}

func (st *state) recordCompositeParamBits(fnObj *types.Func, lit *ast.CompositeLit, varBits map[types.Object]uint64) bool {
	typ := st.pass.TypesInfo.TypeOf(lit)
	if typ == nil {
		return false
	}
	u, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	changed := false
	tn := namedTypeObj(typ)
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				if bits := st.exprParamBits(kv.Value, varBits); bits != 0 {
					fid := fieldID{typeName: tn, field: key.Name}
					if tn == nil {
						fid.anon = u
					}
					if st.addFieldParamBits(fnObj, fid, bits) {
						changed = true
					}
				}
			}
		} else if i < u.NumFields() {
			if bits := st.exprParamBits(elt, varBits); bits != 0 {
				fid := fieldID{typeName: tn, field: u.Field(i).Name()}
				if tn == nil {
					fid.anon = u
				}
				if st.addFieldParamBits(fnObj, fid, bits) {
					changed = true
				}
			}
		}
	}
	return changed
}

func (st *state) addFieldParamBits(fn *types.Func, fid fieldID, bits uint64) bool {
	if st.funcFldParams[fn] == nil {
		st.funcFldParams[fn] = map[fieldID]uint64{}
	}
	if st.funcFldParams[fn][fid]|bits != st.funcFldParams[fn][fid] {
		st.funcFldParams[fn][fid] |= bits
		return true
	}
	return false
}

func (st *state) exprParamBits(expr ast.Expr, varBits map[types.Object]uint64) uint64 {
	if expr == nil {
		return 0
	}
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if obj := st.pass.TypesInfo.ObjectOf(e); obj != nil {
			return varBits[obj]
		}
	case *ast.UnaryExpr:
		return st.exprParamBits(e.X, varBits)
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return st.exprParamBits(e.X, varBits) | st.exprParamBits(e.Y, varBits)
		}
	case *ast.CallExpr:
		fn := calledFunc(st.pass, e)
		if fn == nil {
			if id, ok := ast.Unparen(e.Fun).(*ast.Ident); ok && id.Name == "append" {
				var bits uint64
				for _, arg := range e.Args {
					bits |= st.exprParamBits(arg, varBits)
				}
				return bits
			}
			if len(e.Args) == 1 && st.pass.TypesInfo.Types[e.Fun].IsType() {
				return st.exprParamBits(e.Args[0], varBits)
			}
			return 0
		}
		if isOutsideErrorCall(fn) || isPrinterFormat(fn) {
			return 0
		}
		if isStringPassThrough(fn) || isPkgFunc(fn, "fmt", "Sprintf") || isPkgFunc(fn, "fmt", "Sprint") {
			var bits uint64
			for _, arg := range e.Args {
				bits |= st.exprParamBits(arg, varBits)
			}
			return bits
		}
		if mask := st.retParamBitsOf(fn); mask != 0 {
			var bits uint64
			for i, arg := range e.Args {
				if i < 64 && mask&(1<<uint(i)) != 0 {
					bits |= st.exprParamBits(arg, varBits)
				}
			}
			return bits
		}
	}
	return 0
}

func (st *state) retParamBitsOf(fn *types.Func) uint64 {
	if fn == nil {
		return 0
	}
	if fn.Pkg() == st.pass.Pkg {
		return st.funcRetParams[fn]
	}
	if fact := st.importFuncFact(fn); fact != nil {
		return fact.RetParamBits
	}
	return 0
}
