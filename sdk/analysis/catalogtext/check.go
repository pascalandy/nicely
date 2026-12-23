package catalogtext

import (
	"go/ast"
	"go/constant"
	"go/types"
)

// checkSinks visits every display sink and reports violations.
func (st *state) checkSinks() {
	for _, file := range st.files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				fnObj, _ := st.pass.TypesInfo.Defs[fn.Name].(*types.Func)
				if isOutsideErrorCall(fnObj) {
					continue
				}
			}
			st.checkNode(decl)
		}
	}
}

func (st *state) checkNode(root ast.Node) {
	ast.Inspect(root, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CompositeLit:
			typ := st.pass.TypesInfo.TypeOf(node)
			if typ == nil {
				break
			}
			stct, _ := typ.Underlying().(*types.Struct)
			for i, elt := range node.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok {
						if kind := fieldSinkKind(typ, key.Name); kind != SinkNone {
							st.checkExprAtSink(kv.Value, kind)
						}
					}
				} else if stct != nil && i < stct.NumFields() {
					if kind := fieldSinkKind(typ, stct.Field(i).Name()); kind != SinkNone {
						st.checkExprAtSink(elt, kind)
					}
				}
			}
		case *ast.AssignStmt:
			if len(node.Lhs) == len(node.Rhs) {
				for i, lhs := range node.Lhs {
					if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok {
						if kind := fieldSinkKind(st.pass.TypesInfo.TypeOf(sel.X), sel.Sel.Name); kind != SinkNone {
							st.checkExprAtSink(node.Rhs[i], kind)
						}
					}
				}
			}
		case *ast.CallExpr:
			st.checkCallSink(node)
		}
		return true
	})
}

func (st *state) checkCallSink(call *ast.CallExpr) {
	fn := calledFunc(st.pass, call)
	if isCobraCompDebug(fn) {
		return
	}
	if isOutsideErrorCall(fn) && len(call.Args) == 1 {
		t := st.evalExpr(call.Args[0])
		if t.HasOwnErr {
			st.report(call.Args[0].Pos(), "i18n.OutsideError is only for outside errors, not Nicely's own English prose (%q at %s); translate it in en.toml", t.OwnErrSample, t.OwnErrWhere)
		}
		return
	}
	if idx, ok := isPrinterCall(fn); ok {
		for i := idx; i < len(call.Args); i++ {
			st.checkExprAtSink(call.Args[i], SinkTemplateData)
		}
		return
	}
	if isPkgFunc(fn, tuiPkg, "Checks") && len(call.Args) == 2 {
		st.checkExprAtSink(call.Args[1], SinkHumanText)
		return
	}
	if isPkgFunc(fn, tuiPkg, "Problems") && len(call.Args) == 4 {
		st.checkExprAtSink(call.Args[3], SinkHumanText)
		return
	}
	if isPkgFunc(fn, providerPkg, "PrintLine") && len(call.Args) == 2 {
		st.checkExprAtSink(call.Args[1], SinkHumanText)
		return
	}
	if idx, ok := isPflagUsageCall(fn); ok && idx < len(call.Args) {
		st.checkExprAtSink(call.Args[idx], SinkHumanText)
		return
	}
	if isPkgFunc(fn, "fmt", "Print") || isPkgFunc(fn, "fmt", "Println") {
		for _, arg := range call.Args {
			st.checkWriteArg(arg)
		}
		return
	}
	if isPkgFunc(fn, "fmt", "Printf") && len(call.Args) >= 1 {
		st.checkFmtWrite(call.Args[0], call.Args[1:])
		return
	}
	if (isPkgFunc(fn, "fmt", "Fprint") || isPkgFunc(fn, "fmt", "Fprintln")) && len(call.Args) >= 2 {
		if st.isHumanStream(call.Args[0]) {
			for _, arg := range call.Args[1:] {
				st.checkWriteArg(arg)
			}
		}
		return
	}
	if isPkgFunc(fn, "fmt", "Fprintf") && len(call.Args) >= 2 {
		if st.isHumanStream(call.Args[0]) {
			st.checkFmtWrite(call.Args[1], call.Args[2:])
		}
		return
	}
	if isPkgFunc(fn, "io", "WriteString") && len(call.Args) == 2 {
		if st.isHumanStream(call.Args[0]) {
			st.checkExprAtSink(call.Args[1], SinkHumanWrite)
		}
		return
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "Write" && len(call.Args) == 1 {
		if st.isHumanStream(sel.X) {
			st.checkExprAtSink(call.Args[0], SinkHumanWrite)
		}
		return
	}
	for idx, kind := range st.sinkParamsOf(fn) {
		if isVariadicParam(fn, idx) {
			for i := idx; i < len(call.Args); i++ {
				st.checkExprAtSink(call.Args[i], kind)
			}
		} else if idx < len(call.Args) {
			st.checkExprAtSink(call.Args[idx], kind)
		}
	}
}

func (st *state) checkWriteArg(arg ast.Expr) {
	if isErrorType(st.pass.TypesInfo.TypeOf(arg)) {
		st.report(arg.Pos(), "human stream write formats raw error directly; translate it via en.toml or wrap an outside error with i18n.OutsideError")
		return
	}
	st.checkExprAtSink(arg, SinkHumanWrite)
}

func (st *state) checkFmtWrite(format ast.Expr, args []ast.Expr) {
	if tv, ok := st.pass.TypesInfo.Types[format]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		s := constant.StringVal(tv.Value)
		if isFmtProse(s) {
			st.report(format.Pos(), "hardcoded English prose %q written to human stream; move it to en.toml and render with Printer.T or Printer.N", s)
		}
	} else {
		st.checkExprAtSink(format, SinkHumanWrite)
	}
	for _, arg := range args {
		st.checkWriteArg(arg)
	}
}

func (st *state) checkExprAtSink(expr ast.Expr, kind SinkKind) {
	if expr == nil {
		return
	}
	if kind == SinkTemplateData {
		st.checkTemplateData(expr)
		return
	}
	t := st.evalExpr(expr)
	switch kind {
	case SinkHumanText:
		switch {
		case t.HasProse:
			st.report(expr.Pos(), "hardcoded English prose %q (from %s) reaches human text; move it to en.toml and render with Printer.T or Printer.N", t.ProseSample, t.ProseWhere)
		case t.HasRawErr:
			st.report(expr.Pos(), "raw err.Error() (from %s) reaches human text; translate known errors or quote an outside error via i18n.OutsideError", t.RawErrWhere)
		case t.HasLetters:
			st.report(expr.Pos(), "hardcoded text %q reaches human text; move it to en.toml and render with Printer.T or Printer.N", t.LetterSample)
		}
	case SinkHint:
		switch {
		case t.HasProse && !t.IsCommand:
			st.report(expr.Pos(), "hardcoded English prose %q (from %s) reaches hint; move it to en.toml or pass an ncly command", t.ProseSample, t.ProseWhere)
		case t.HasRawErr:
			st.report(expr.Pos(), "raw err.Error() (from %s) reaches hint; translate known errors or quote an outside error via i18n.OutsideError", t.RawErrWhere)
		case t.HasLetters && !t.IsCommand:
			st.report(expr.Pos(), "hardcoded text %q reaches hint; move it to en.toml or pass an ncly command", t.LetterSample)
		}
	case SinkHumanWrite:
		switch {
		case t.HasProse:
			st.report(expr.Pos(), "hardcoded English prose %q (from %s) reaches human output; move it to en.toml and render with Printer.T or Printer.N", t.ProseSample, t.ProseWhere)
		case t.HasRawErr:
			st.report(expr.Pos(), "raw err.Error() (from %s) reaches human output; translate known errors or quote an outside error via i18n.OutsideError", t.RawErrWhere)
		}
	}
}

func (st *state) checkTemplateData(expr ast.Expr) {
	if lit, ok := ast.Unparen(expr).(*ast.CompositeLit); ok {
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			vt := st.evalExpr(kv.Value)
			switch {
			case vt.HasProse:
				st.report(kv.Value.Pos(), "hardcoded English prose %q (from %s) passed as template data; move it to en.toml", vt.ProseSample, vt.ProseWhere)
			case vt.HasRawErr:
				st.report(kv.Value.Pos(), "raw err.Error() (from %s) passed as template data; translate known errors or wrap an outside error with i18n.OutsideError", vt.RawErrWhere)
			case isErrorType(st.pass.TypesInfo.TypeOf(kv.Value)):
				st.report(kv.Value.Pos(), "raw error value passed as template data; translate known errors or wrap an outside error with i18n.OutsideError")
			}
		}
		return
	}
	t := st.evalExpr(expr)
	switch {
	case t.HasMapProse:
		st.report(expr.Pos(), "template data carries hardcoded English prose %q (from %s); move it to en.toml", t.MapProse, t.MapProseAt)
	case t.HasMapRawErr:
		st.report(expr.Pos(), "template data carries raw err.Error() (from %s); translate known errors or wrap an outside error with i18n.OutsideError", t.MapRawErrAt)
	}
}
