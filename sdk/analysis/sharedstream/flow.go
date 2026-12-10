package sharedstream

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"

	"golang.org/x/tools/go/analysis"
)

// walker performs a forward walk of one function body.
// It checks a child's live streams when that child runs, passes to a child
// call, or returns, and joins branch states by intersection.
type walker struct {
	pass     *analysis.Pass
	reported map[token.Pos]bool
}

func (w *walker) walkBlock(stmts []ast.Stmt, state map[objKey]streamState) (map[objKey]streamState, bool) {
	cur := maps.Clone(state)
	for _, stmt := range stmts {
		var falls bool
		cur, falls = w.walkStmt(stmt, cur)
		if !falls {
			return nil, false
		}
	}
	return cur, true
}

func (w *walker) walkStmt(stmt ast.Stmt, cur map[objKey]streamState) (map[objKey]streamState, bool) {
	if stmt == nil {
		return cur, true
	}
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		return w.walkBlock(s.List, cur)
	case *ast.AssignStmt:
		w.walkAssign(s.Lhs, s.Rhs, cur)
	case *ast.DeclStmt:
		if decl, ok := s.Decl.(*ast.GenDecl); ok {
			for _, spec := range decl.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					w.walkAssign(identExprs(vs.Names), vs.Values, cur)
				}
			}
		}
	case *ast.IfStmt:
		return w.walkIf(s, cur)
	case *ast.SwitchStmt:
		if cur, ok := w.walkStmt(s.Init, cur); ok {
			w.inspectExpr(s.Tag, cur, nil)
			return w.walkCases(s.Body.List, cur)
		}
		return nil, false
	case *ast.TypeSwitchStmt:
		if cur, ok := w.walkStmt(s.Init, cur); ok {
			if cur, ok = w.walkStmt(s.Assign, cur); ok {
				return w.walkCases(s.Body.List, cur)
			}
		}
		return nil, false
	case *ast.SelectStmt:
		return w.walkSelect(s, cur)
	case *ast.ForStmt:
		if cur, ok := w.walkStmt(s.Init, cur); ok {
			w.invalidateMutated(cur, s.Body, s.Post)
			w.inspectExpr(s.Cond, cur, nil)
			_, _ = w.walkBlock(s.Body.List, cur)
			_, _ = w.walkStmt(s.Post, maps.Clone(cur))
		}
	case *ast.RangeStmt:
		w.inspectExpr(s.X, cur, nil)
		w.invalidateMutated(cur, s.Body)
		_, _ = w.walkBlock(s.Body.List, cur)
	case *ast.ReturnStmt:
		for _, r := range s.Results {
			w.inspectExpr(r, cur, nil)
			w.checkExprChild(r, cur)
		}
		return nil, false
	case *ast.BranchStmt:
		return nil, false
	case *ast.LabeledStmt:
		clear(cur)
		return w.walkStmt(s.Stmt, cur)
	case *ast.DeferStmt:
		w.inspectExpr(s.Call, cur, nil)
	case *ast.GoStmt:
		w.inspectExpr(s.Call, cur, nil)
	case *ast.ExprStmt:
		w.inspectExpr(s.X, cur, nil)
	case *ast.SendStmt:
		w.inspectExpr(s.Chan, cur, nil)
		w.inspectExpr(s.Value, cur, nil)
		w.checkExprChild(s.Value, cur)
	}
	return cur, true
}

func (w *walker) walkAssign(lhss, rhss []ast.Expr, cur map[objKey]streamState) {
	skip := map[*ast.CompositeLit]bool{}
	if len(lhss) == len(rhss) {
		for i, lhs := range lhss {
			if _, ok := keyOf(w.pass, lhs); ok {
				if lit, ok := childLit(w.pass, rhss[i]); ok {
					skip[lit] = true
				}
			}
		}
	}
	for _, rhs := range rhss {
		w.inspectExpr(rhs, cur, skip)
	}
	for i, lhs := range lhss {
		if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && isStream(sel.Sel.Name) && isChild(w.pass.TypesInfo.TypeOf(sel.X)) {
			if key, ok := keyOf(w.pass, sel.X); ok && i < len(rhss) {
				st := cur[key]
				if sel.Sel.Name == "Stdout" {
					st.out = rhss[i]
				} else {
					st.err = rhss[i]
				}
				cur[key] = st
			}
			continue
		}
		key, ok := keyOf(w.pass, lhs)
		if !ok {
			continue
		}
		if key.field == nil {
			clearFields(cur, key.base)
		}
		if !isChild(w.pass.TypesInfo.TypeOf(lhs)) {
			continue
		}
		if len(lhss) == len(rhss) {
			if lit, ok := childLit(w.pass, rhss[i]); ok {
				cur[key] = litStreams(lit)
				continue
			}
			if src, ok := keyOf(w.pass, stripAddr(rhss[i])); ok {
				if st, exists := cur[src]; exists {
					cur[key] = st
					continue
				}
			}
		}
		delete(cur, key)
	}
}

func (w *walker) walkIf(s *ast.IfStmt, cur map[objKey]streamState) (map[objKey]streamState, bool) {
	var ok bool
	if cur, ok = w.walkStmt(s.Init, cur); !ok {
		return nil, false
	}
	w.inspectExpr(s.Cond, cur, nil)
	thenState, thenFalls := w.walkBlock(s.Body.List, cur)
	elseState, elseFalls := maps.Clone(cur), true
	if s.Else != nil {
		elseState, elseFalls = w.walkStmt(s.Else, elseState)
	}
	switch {
	case !thenFalls && !elseFalls:
		return nil, false
	case !elseFalls:
		return thenState, true
	case !thenFalls:
		return elseState, true
	default:
		return join(thenState, elseState), true
	}
}

func (w *walker) walkCases(clauses []ast.Stmt, cur map[objKey]streamState) (map[objKey]streamState, bool) {
	var branches []map[objKey]streamState
	hasDefault := false
	for _, raw := range clauses {
		cc, ok := raw.(*ast.CaseClause)
		if !ok {
			continue
		}
		hasDefault = hasDefault || cc.List == nil
		for _, expr := range cc.List {
			w.inspectExpr(expr, cur, nil)
		}
		if out, falls := w.walkBlock(cc.Body, cur); falls {
			branches = append(branches, out)
		}
	}
	if !hasDefault {
		branches = append(branches, maps.Clone(cur))
	}
	return joinAll(branches)
}

func (w *walker) walkSelect(s *ast.SelectStmt, cur map[objKey]streamState) (map[objKey]streamState, bool) {
	var branches []map[objKey]streamState
	for _, raw := range s.Body.List {
		cc, ok := raw.(*ast.CommClause)
		if !ok {
			continue
		}
		if branch, ok := w.walkStmt(cc.Comm, maps.Clone(cur)); ok {
			if out, falls := w.walkBlock(cc.Body, branch); falls {
				branches = append(branches, out)
			}
		}
	}
	return joinAll(branches)
}

type fieldMask struct{ whole, out, err bool }

func (w *walker) invalidateMutated(cur map[objKey]streamState, nodes ...ast.Node) {
	mut := map[objKey]fieldMask{}
	for _, root := range nodes {
		if root == nil {
			continue
		}
		ast.Inspect(root, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, lhs := range assign.Lhs {
				if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && isStream(sel.Sel.Name) && isChild(w.pass.TypesInfo.TypeOf(sel.X)) {
					if key, ok := keyOf(w.pass, sel.X); ok {
						m := mut[key]
						if sel.Sel.Name == "Stdout" {
							m.out = true
						} else {
							m.err = true
						}
						mut[key] = m
					}
					continue
				}
				if key, ok := keyOf(w.pass, lhs); ok {
					m := mut[key]
					m.whole = true
					mut[key] = m
				}
			}
			return true
		})
	}
	for key, m := range mut {
		if m.whole {
			delete(cur, key)
			if key.field == nil {
				clearFields(cur, key.base)
			}
			continue
		}
		st, ok := cur[key]
		if !ok {
			continue
		}
		if m.out {
			st.out = nil
		}
		if m.err {
			st.err = nil
		}
		cur[key] = st
	}
}

// inspectExpr checks direct child literals and child-executing calls inside
// expr. Literals in skip belong to a tracked assignment and wait for use.
func (w *walker) inspectExpr(expr ast.Expr, cur map[objKey]streamState, skip map[*ast.CompositeLit]bool) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			w.invalidateMutated(cur, n.Body)
			return false
		case *ast.CompositeLit:
			if !skip[n] && isChild(w.pass.TypesInfo.TypeOf(n)) {
				w.check(litStreams(n))
			}
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok && isExecCall(w.pass, sel) {
				w.checkExprChild(sel.X, cur)
			}
			if sig := callSignature(w.pass, n.Fun); sig != nil {
				params := sig.Params()
				for i, arg := range n.Args {
					if isChild(paramTypeAt(params, sig.Variadic(), i)) {
						w.checkExprChild(arg, cur)
					}
				}
			}
		}
		return true
	})
}

func (w *walker) checkExprChild(expr ast.Expr, cur map[objKey]streamState) {
	if key, ok := keyOf(w.pass, stripAddr(expr)); ok {
		if st, exists := cur[key]; exists {
			w.check(st)
		}
	}
}

func joinAll(branches []map[objKey]streamState) (map[objKey]streamState, bool) {
	if len(branches) == 0 {
		return nil, false
	}
	merged := branches[0]
	for _, b := range branches[1:] {
		merged = join(merged, b)
	}
	return merged, true
}

func join(a, b map[objKey]streamState) map[objKey]streamState {
	out := map[objKey]streamState{}
	for k, sa := range a {
		sb, ok := b[k]
		if !ok {
			continue
		}
		var merged streamState
		if sa.out == sb.out {
			merged.out = sa.out
		}
		if sa.err == sb.err {
			merged.err = sa.err
		}
		out[k] = merged
	}
	return out
}

func clearFields(cur map[objKey]streamState, base types.Object) {
	for k := range cur {
		if k.base == base && k.field != nil {
			delete(cur, k)
		}
	}
}

func identExprs(ids []*ast.Ident) []ast.Expr {
	out := make([]ast.Expr, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}
