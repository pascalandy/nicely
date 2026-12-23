package catalogtext

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

func (st *state) evalExpr(expr ast.Expr) Taint {
	if expr == nil {
		return Taint{}
	}
	expr = ast.Unparen(expr)
	// Constant string expression (literal, const, or constant concatenation).
	if tv, ok := st.pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		s := constant.StringVal(tv.Value)
		t := Taint{IsCommand: isCommandHint(s)}
		if hasLetters(s) {
			t.HasLetters = true
			t.LetterSample = s
		}
		if isProse(s) {
			t.HasProse = true
			t.ProseSample = s
			t.ProseWhere = st.posString(expr.Pos())
		}
		return t
	}
	switch e := expr.(type) {
	case *ast.Ident:
		obj := st.pass.TypesInfo.ObjectOf(e)
		if obj == nil {
			return Taint{}
		}
		if t, ok := st.varTaint[obj]; ok {
			return t
		}
		return Taint{}
	case *ast.UnaryExpr:
		return st.evalExpr(e.X)
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return Taint{}
		}
		return st.evalAdd(e)
	case *ast.SelectorExpr:
		if fid, ok := st.selectorFieldID(e); ok {
			return st.lookupField(fid)
		}
		return Taint{}
	case *ast.IndexExpr:
		t := st.evalExpr(e.X)
		if typ := st.pass.TypesInfo.TypeOf(e.X); typ != nil {
			if _, isMap := typ.Underlying().(*types.Map); isMap {
				return mapElemTaint(t)
			}
		}
		return t
	case *ast.SliceExpr:
		return st.evalExpr(e.X)
	case *ast.CompositeLit:
		return st.evalCompositeLit(e)
	case *ast.CallExpr:
		return st.evalCall(e)
	}
	return Taint{}
}

func (st *state) evalAdd(e *ast.BinaryExpr) Taint {
	var parts []ast.Expr
	var collect func(ast.Expr)
	collect = func(x ast.Expr) {
		x = ast.Unparen(x)
		if b, ok := x.(*ast.BinaryExpr); ok && b.Op == token.ADD {
			collect(b.X)
			collect(b.Y)
			return
		}
		parts = append(parts, x)
	}
	collect(e)
	var out Taint
	var lits []string
	allCmd := true
	for i, part := range parts {
		pt := st.evalExpr(part)
		out.merge(pt)
		if tv, ok := st.pass.TypesInfo.Types[part]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			s := constant.StringVal(tv.Value)
			lits = append(lits, s)
			if i == 0 && !isCommandHint(s) {
				allCmd = false
			} else if i > 0 && hasLetters(s) && !isFlagFragment(strings.TrimSpace(s)) {
				allCmd = false
			}
		} else if (pt.HasLetters || pt.HasProse) && !pt.IsCommand {
			allCmd = false
		}
	}
	out.IsCommand = allCmd
	if !allCmd && !out.HasProse && combinedProse(lits) {
		out.HasProse = true
		out.ProseSample = strings.TrimSpace(strings.Join(lits, " "))
		out.ProseWhere = st.posString(e.Pos())
		out.IsCommand = false
	}
	return out
}

func (st *state) evalCompositeLit(lit *ast.CompositeLit) Taint {
	typ := st.pass.TypesInfo.TypeOf(lit)
	if typ == nil {
		return Taint{}
	}
	switch u := typ.Underlying().(type) {
	case *types.Map:
		var out Taint
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				vt := st.evalExpr(kv.Value)
				if vt.HasLetters && !out.HasMapLetters {
					out.HasMapLetters, out.MapLetters = true, vt.LetterSample
				}
				if vt.HasProse && !out.HasMapProse {
					out.HasMapProse, out.MapProse, out.MapProseAt = true, vt.ProseSample, vt.ProseWhere
				}
				if (vt.HasRawErr || isErrorType(st.pass.TypesInfo.TypeOf(kv.Value))) && !out.HasMapRawErr {
					out.HasMapRawErr = true
					out.MapRawErrAt = firstNonEmpty(vt.RawErrWhere, st.posString(kv.Value.Pos()))
				}
			}
		}
		return out
	case *types.Slice:
		var out Taint
		// A string slice starting with "ncly" builds a CLI command hint.
		if len(lit.Elts) > 0 {
			if tv, ok := st.pass.TypesInfo.Types[lit.Elts[0]]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
				if constant.StringVal(tv.Value) == "ncly" {
					out.IsCommand = true
					out.HasLetters = true
					out.LetterSample = "ncly"
					return out
				}
			}
		}
		for _, elt := range lit.Elts {
			out.merge(st.evalExpr(elt))
		}
		return out
	case *types.Struct:
		// An error struct literal built with prose counts as an own error.
		if isErrorType(typ) || isErrorType(types.NewPointer(typ)) {
			for i, elt := range lit.Elts {
				val := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					val = kv.Value
				} else if i >= u.NumFields() {
					continue
				}
				vt := st.evalExpr(val)
				if vt.HasProse {
					return Taint{HasOwnErr: true, OwnErrSample: vt.ProseSample, OwnErrWhere: vt.ProseWhere}
				}
			}
		}
	}
	return Taint{}
}

func (st *state) evalCall(call *ast.CallExpr) Taint {
	if isErrorCall(st.pass, call) {
		return Taint{HasRawErr: true, RawErrWhere: st.posString(call.Pos())}
	}
	fn := calledFunc(st.pass, call)
	if fn == nil {
		if id, ok := ast.Unparen(call.Fun).(*ast.Ident); ok && id.Name == "append" {
			var out Taint
			for _, arg := range call.Args {
				out.merge(st.evalExpr(arg))
			}
			return out
		}
		if len(call.Args) == 1 && st.pass.TypesInfo.Types[call.Fun].IsType() {
			return st.evalExpr(call.Args[0])
		}
		return Taint{}
	}
	if isOutsideErrorCall(fn) || isPrinterFormat(fn) {
		return Taint{}
	}
	if isPkgFunc(fn, "errors", "New") && len(call.Args) == 1 {
		t := st.evalExpr(call.Args[0])
		if t.HasProse || t.HasLetters {
			return Taint{HasOwnErr: true, OwnErrSample: firstNonEmpty(t.ProseSample, t.LetterSample), OwnErrWhere: st.posString(call.Pos())}
		}
		return Taint{}
	}
	if isPkgFunc(fn, "fmt", "Errorf") && len(call.Args) >= 1 {
		t := st.evalFmtCall(call.Args[0], call.Args[1:])
		if t.HasProse {
			return Taint{HasOwnErr: true, OwnErrSample: t.ProseSample, OwnErrWhere: t.ProseWhere}
		}
		return Taint{}
	}
	if isPkgFunc(fn, "fmt", "Sprintf") && len(call.Args) >= 1 {
		return st.evalFmtCall(call.Args[0], call.Args[1:])
	}
	if isPkgFunc(fn, "fmt", "Sprint") {
		var out Taint
		for _, arg := range call.Args {
			out.merge(st.evalExpr(arg))
		}
		return out
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "String" && len(call.Args) == 0 {
		if isBuilderType(st.pass.TypesInfo.TypeOf(sel.X)) {
			return st.evalExpr(sel.X)
		}
	}
	if isStringPassThrough(fn) {
		var out Taint
		for _, arg := range call.Args {
			out.merge(st.evalExpr(arg))
		}
		return out
	}
	var out Taint
	if fn.Pkg() == st.pass.Pkg {
		if t, ok := st.funcRetTaint[fn]; ok {
			out.merge(t)
		}
	} else if fact := st.importFuncFact(fn); fact != nil {
		out.merge(fact.ReturnTaint)
	}
	if mask := st.retParamBitsOf(fn); mask != 0 {
		for i, arg := range call.Args {
			if i < 64 && mask&(1<<uint(i)) != 0 {
				out.merge(st.evalExpr(arg))
			}
		}
	}
	return out
}

func (st *state) evalFmtCall(format ast.Expr, args []ast.Expr) Taint {
	var out Taint
	if tv, ok := st.pass.TypesInfo.Types[format]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		s := constant.StringVal(tv.Value)
		if isFmtProse(s) {
			out.HasProse = true
			out.ProseSample = s
			out.ProseWhere = st.posString(format.Pos())
		}
	} else {
		out.merge(st.evalExpr(format))
	}
	for _, arg := range args {
		out.merge(st.evalExpr(arg))
		if isErrorType(st.pass.TypesInfo.TypeOf(arg)) {
			out.HasRawErr = true
			if out.RawErrWhere == "" {
				out.RawErrWhere = st.posString(arg.Pos())
			}
		}
	}
	return out
}
