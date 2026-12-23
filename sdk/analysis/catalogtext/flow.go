package catalogtext

import (
	"go/ast"
	"go/types"
)

// propagateTaint runs a bounded fixed-point over package declarations and function bodies.
func (st *state) propagateTaint() {
	for range 16 {
		changed := false
		for _, file := range st.files {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						vs, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}
						for i, val := range vs.Values {
							t := st.evalExpr(val)
							if i < len(vs.Names) {
								if obj := st.pass.TypesInfo.Defs[vs.Names[i]]; obj != nil && st.mergeVar(obj, t) {
									changed = true
								}
							}
							if st.recordCompositeTaints(val) {
								changed = true
							}
						}
					}
				case *ast.FuncDecl:
					if d.Body == nil {
						continue
					}
					fnObj, _ := st.pass.TypesInfo.Defs[d.Name].(*types.Func)
					if isOutsideErrorCall(fnObj) {
						continue
					}
					if st.walkTaintBody(d.Body, fnObj) {
						changed = true
					}
				}
			}
		}
		if !changed {
			break
		}
	}
}

func (st *state) walkTaintBody(body *ast.BlockStmt, currentFn *types.Func) bool {
	changed := false
	var walk func(n ast.Node, fn *types.Func) bool
	walk = func(n ast.Node, fn *types.Func) bool {
		if n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.FuncLit:
			if node.Body != nil {
				ast.Inspect(node.Body, func(inner ast.Node) bool {
					return walk(inner, nil)
				})
			}
			return false
		case *ast.AssignStmt:
			if st.handleAssignTaint(node) {
				changed = true
			}
		case *ast.ValueSpec:
			for i, val := range node.Values {
				t := st.evalExpr(val)
				if i < len(node.Names) {
					if obj := st.pass.TypesInfo.Defs[node.Names[i]]; obj != nil && st.mergeVar(obj, t) {
						changed = true
					}
				}
			}
		case *ast.RangeStmt:
			if node.Value != nil {
				if id, ok := ast.Unparen(node.Value).(*ast.Ident); ok {
					if obj := st.pass.TypesInfo.ObjectOf(id); obj != nil {
						rt := st.evalExpr(node.X)
						if typ := st.pass.TypesInfo.TypeOf(node.X); typ != nil {
							if _, isMap := typ.Underlying().(*types.Map); isMap {
								rt = mapElemTaint(rt)
							}
						}
						if st.mergeVar(obj, rt) {
							changed = true
						}
					}
				}
			}
		case *ast.CompositeLit:
			if st.recordCompositeTaints(node) {
				changed = true
			}
		case *ast.CallExpr:
			if st.handleCallTaint(node) {
				changed = true
			}
		case *ast.ReturnStmt:
			if fn != nil {
				for _, res := range node.Results {
					t := st.evalExpr(res)
					cur := st.funcRetTaint[fn]
					if cur.merge(t) {
						st.funcRetTaint[fn] = cur
						changed = true
					}
				}
			}
		}
		return true
	}
	ast.Inspect(body, func(n ast.Node) bool { return walk(n, currentFn) })
	return changed
}

func (st *state) handleAssignTaint(as *ast.AssignStmt) bool {
	changed := false
	if len(as.Lhs) != len(as.Rhs) {
		if len(as.Rhs) == 1 {
			t := st.evalExpr(as.Rhs[0])
			for i, lhs := range as.Lhs {
				if id, ok := ast.Unparen(lhs).(*ast.Ident); ok {
					if obj := st.pass.TypesInfo.ObjectOf(id); obj != nil {
						if isErrorType(obj.Type()) && t.HasOwnErr {
							if st.mergeVar(obj, Taint{HasOwnErr: true, OwnErrSample: t.OwnErrSample, OwnErrWhere: t.OwnErrWhere}) {
								changed = true
							}
						} else if !isErrorType(obj.Type()) && (t.hasVisibleTaint() || (i == 0 && t.HasLetters)) {
							if st.mergeVar(obj, t) {
								changed = true
							}
						}
					}
				}
			}
		}
		return changed
	}
	for i, lhs := range as.Lhs {
		rhs := as.Rhs[i]
		t := st.evalExpr(rhs)
		switch target := ast.Unparen(lhs).(type) {
		case *ast.Ident:
			if obj := st.pass.TypesInfo.ObjectOf(target); obj != nil && st.mergeVar(obj, t) {
				changed = true
			}
		case *ast.IndexExpr:
			if id, ok := ast.Unparen(target.X).(*ast.Ident); ok {
				if obj := st.pass.TypesInfo.ObjectOf(id); obj != nil {
					if isErrorType(st.pass.TypesInfo.TypeOf(rhs)) {
						t.HasRawErr = true
						if t.RawErrWhere == "" {
							t.RawErrWhere = st.posString(rhs.Pos())
						}
					}
					if st.mergeMapValue(obj, t) {
						changed = true
					}
				}
			}
		case *ast.SelectorExpr:
			if fid, ok := st.selectorFieldID(target); ok && st.mergeField(fid, t) {
				changed = true
			}
		}
	}
	return changed
}

func (st *state) handleCallTaint(call *ast.CallExpr) bool {
	changed := false
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "WriteString" && len(call.Args) == 1 {
		if isBuilderType(st.pass.TypesInfo.TypeOf(sel.X)) {
			if obj := identOf(st.pass, sel.X); obj != nil && st.mergeVar(obj, st.evalExpr(call.Args[0])) {
				changed = true
			}
		}
	}
	fn := calledFunc(st.pass, call)
	if isPkgFunc(fn, "fmt", "Fprintf") && len(call.Args) >= 2 {
		if obj := addrIdentOf(st.pass, call.Args[0]); obj != nil && isBuilderType(obj.Type()) {
			if st.mergeVar(obj, st.evalFmtCall(call.Args[1], call.Args[2:])) {
				changed = true
			}
		}
	}
	if (isPkgFunc(fn, "fmt", "Fprint") || isPkgFunc(fn, "fmt", "Fprintln")) && len(call.Args) >= 2 {
		if obj := addrIdentOf(st.pass, call.Args[0]); obj != nil && isBuilderType(obj.Type()) {
			for _, arg := range call.Args[1:] {
				if st.mergeVar(obj, st.evalExpr(arg)) {
					changed = true
				}
			}
		}
	}
	if isPkgFunc(fn, "maps", "Copy") && len(call.Args) == 2 {
		if dst := identOf(st.pass, call.Args[0]); dst != nil && st.mergeVar(dst, st.evalExpr(call.Args[1])) {
			changed = true
		}
	}
	if fn != nil && fn.Pkg() == st.pass.Pkg {
		for fid, mask := range st.funcFldParams[fn] {
			for i, arg := range call.Args {
				if i < 64 && mask&(1<<uint(i)) != 0 && st.mergeField(fid, st.evalExpr(arg)) {
					changed = true
				}
			}
		}
	}
	return changed
}

func (st *state) recordCompositeTaints(expr ast.Expr) bool {
	lit, ok := stripAddr(expr).(*ast.CompositeLit)
	if !ok {
		return false
	}
	changed := false
	typ := st.pass.TypesInfo.TypeOf(lit)
	if typ == nil {
		return false
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		tn := namedTypeObj(typ)
		for i, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok {
					fid := fieldID{typeName: tn, field: key.Name}
					if tn == nil {
						fid.anon = u
					}
					if st.mergeField(fid, st.evalExpr(kv.Value)) {
						changed = true
					}
				}
			} else if i < u.NumFields() {
				fid := fieldID{typeName: tn, field: u.Field(i).Name()}
				if tn == nil {
					fid.anon = u
				}
				if st.mergeField(fid, st.evalExpr(elt)) {
					changed = true
				}
			}
		}
	case *types.Slice:
		for _, elt := range lit.Elts {
			if st.recordCompositeTaints(elt) {
				changed = true
			}
		}
	case *types.Map:
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok && st.recordCompositeTaints(kv.Value) {
				changed = true
			}
		}
	}
	return changed
}
