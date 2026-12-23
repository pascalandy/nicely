package catalogtext

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// namedTypeObj returns the *types.TypeName of t or *t, unwrapping aliases.
func namedTypeObj(t types.Type) *types.TypeName {
	if t == nil {
		return nil
	}
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	return named.Obj()
}

// isErrorType reports whether t implements the built-in error interface.
func isErrorType(t types.Type) bool {
	if t == nil {
		return false
	}
	errType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	return types.Implements(t, errType)
}

// isErrorCall reports whether call is err.Error() on an error-implementing value.
func isErrorCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	if len(call.Args) != 0 {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Error" {
		return false
	}
	if !isErrorType(pass.TypesInfo.TypeOf(sel.X)) {
		return false
	}
	sig, ok := pass.TypesInfo.TypeOf(call.Fun).(*types.Signature)
	if !ok || sig.Results().Len() != 1 {
		return false
	}
	basic, ok := sig.Results().At(0).Type().(*types.Basic)
	return ok && basic.Kind() == types.String
}

// calledFunc returns the *types.Func invoked by call, or nil for closures and interfaces.
func calledFunc(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := pass.TypesInfo.ObjectOf(fun).(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := pass.TypesInfo.ObjectOf(fun.Sel).(*types.Func)
		return fn
	}
	return nil
}

func isPkgFunc(fn *types.Func, pkgPath, name string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath && fn.Name() == name
}

func isMethodOn(fn *types.Func, pkgPath, typeName, method string) bool {
	if fn == nil || fn.Name() != method {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	tn := namedTypeObj(sig.Recv().Type())
	return tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == pkgPath && tn.Name() == typeName
}

// isPrinterCall reports whether fn is (*i18n.Printer).T or .N.
// It returns the parameter index of the variadic template data map.
func isPrinterCall(fn *types.Func) (dataParam int, ok bool) {
	if isMethodOn(fn, i18nPkg, "Printer", "T") {
		return 1, true
	}
	if isMethodOn(fn, i18nPkg, "Printer", "N") {
		return 2, true
	}
	return -1, false
}

// isPrinterFormat reports whether fn is a clean formatting method on *i18n.Printer.
func isPrinterFormat(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	switch fn.Name() {
	case "T", "N", "Number", "Size", "Duration", "Date":
		return isMethodOn(fn, i18nPkg, "Printer", fn.Name())
	}
	return false
}

// isOutsideErrorCall reports whether fn is i18n.OutsideError.
func isOutsideErrorCall(fn *types.Func) bool {
	return isPkgFunc(fn, i18nPkg, "OutsideError")
}

// isCobraCompDebug reports whether fn logs to Cobra's completion debug file.
func isCobraCompDebug(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == cobraPkg && strings.HasPrefix(fn.Name(), "CompDebug")
}

// isPflagUsageCall returns the index of the usage string argument for pflag registration methods.
func isPflagUsageCall(fn *types.Func) (int, bool) {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != pflagPkg {
		return -1, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return -1, false
	}
	tn := namedTypeObj(sig.Recv().Type())
	if tn == nil || tn.Pkg() == nil || tn.Pkg().Path() != pflagPkg || tn.Name() != "FlagSet" {
		return -1, false
	}
	params := sig.Params()
	if params.Len() < 3 {
		return -1, false
	}
	last := params.At(params.Len() - 1)
	if last.Name() != "usage" {
		return -1, false
	}
	basic, ok := last.Type().(*types.Basic)
	if !ok || basic.Kind() != types.String {
		return -1, false
	}
	return params.Len() - 1, true
}

// isHumanStream reports whether expr writes to a human-facing output stream.
func isHumanStream(pass *analysis.Pass, expr ast.Expr, humanVars map[types.Object]bool) bool {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		obj := pass.TypesInfo.ObjectOf(e)
		if obj == nil {
			return false
		}
		if humanVars[obj] {
			return true
		}
		if tn := namedTypeObj(obj.Type()); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == commandPkg && tn.Name() == "Output" {
			return true
		}
		return false
	case *ast.SelectorExpr:
		obj := pass.TypesInfo.ObjectOf(e.Sel)
		if obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "os" && (obj.Name() == "Stdout" || obj.Name() == "Stderr") {
			return true
		}
		if tn := namedTypeObj(pass.TypesInfo.TypeOf(e.X)); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == providerPkg && tn.Name() == "Call" {
			return e.Sel.Name == "Stdout" || e.Sel.Name == "Stderr"
		}
		if tn := namedTypeObj(pass.TypesInfo.TypeOf(e)); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == commandPkg && tn.Name() == "Output" {
			return true
		}
		if obj != nil && humanVars[obj] {
			return true
		}
		return false
	case *ast.CallExpr:
		fn := calledFunc(pass, e)
		if isPkgFunc(fn, tuiPkg, "Output") || isPkgFunc(fn, commandPkg, "NewOutput") {
			return true
		}
		if isMethodOn(fn, cobraPkg, "Command", "OutOrStdout") || isMethodOn(fn, cobraPkg, "Command", "ErrOrStderr") {
			return true
		}
		if len(e.Args) == 1 && pass.TypesInfo.Types[e.Fun].IsType() {
			return isHumanStream(pass, e.Args[0], humanVars)
		}
		return false
	}
	return false
}

// isStringPassThrough reports whether fn transforms a string while keeping its content.
func isStringPassThrough(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	pkg, name := fn.Pkg().Path(), fn.Name()
	switch pkg {
	case i18nPkg:
		return name == "Clip"
	case providerPkg:
		return name == "Display"
	case tuiPkg:
		return name == "Bold" || name == "Muted" || name == "ErrorLabel" || name == "HintLabel"
	case "strconv":
		return name == "Quote" || name == "QuoteToASCII" || name == "QuoteToGraphic"
	case "strings":
		switch name {
		case "TrimSpace", "Trim", "TrimLeft", "TrimRight", "TrimPrefix", "TrimSuffix",
			"ToLower", "ToUpper", "Join", "Replace", "ReplaceAll", "Clone":
			return true
		}
	case "cmp":
		return name == "Or"
	}
	return false
}
