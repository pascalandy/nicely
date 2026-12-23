package catalogtext

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

type fieldArgKey struct {
	fid fieldID
	idx int
}

// collectHumanStreams seeds human output streams and propagates them through
// local aliases, struct fields, caller arguments, and callback fields.
func (st *state) collectHumanStreams() {
	st.seedDisplayWriters()
	fieldArgs := map[fieldArgKey]bool{}
	for range 8 {
		changed := false
		for _, file := range st.files {
			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.ValueSpec:
					for i, val := range node.Values {
						if i < len(node.Names) && st.isHumanStream(val) {
							if obj := st.pass.TypesInfo.Defs[node.Names[i]]; obj != nil && !st.humanVars[obj] {
								st.humanVars[obj] = true
								changed = true
							}
						}
					}
				case *ast.AssignStmt:
					if len(node.Lhs) == len(node.Rhs) {
						for i, lhs := range node.Lhs {
							rhs := node.Rhs[i]
							switch t := ast.Unparen(lhs).(type) {
							case *ast.Ident:
								if obj := st.pass.TypesInfo.ObjectOf(t); obj != nil && !st.humanVars[obj] && st.isHumanStream(rhs) {
									st.humanVars[obj] = true
									changed = true
								}
							case *ast.SelectorExpr:
								if fid, ok := st.selectorFieldID(t); ok {
									if !st.humanFields[fid] && st.isHumanStream(rhs) {
										st.humanFields[fid] = true
										changed = true
									}
									if st.markFieldFuncLit(fid, rhs, fieldArgs) {
										changed = true
									}
								}
							}
						}
					}
				case *ast.CompositeLit:
					if st.propagateCompositeStreams(node, fieldArgs) {
						changed = true
					}
				case *ast.CallExpr:
					if st.propagateCallStreams(node, fieldArgs) {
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

// displayPkgs hold only code that writes to a human. Their callers live in
// other packages, so no call inside them proves that a writer is a stream.
var displayPkgs = map[string]bool{
	commandPkg: true,
	tuiPkg:     true,
	"github.com/pascalandy/nicely/sdk/analysis/catalogtext/testdata/cases/display": true,
}

// seedDisplayWriters marks each io.Writer parameter of a display package.
func (st *state) seedDisplayWriters() {
	if !displayPkgs[st.pass.Pkg.Path()] {
		return
	}
	for _, params := range st.funcParams {
		for _, p := range params {
			if types.TypeString(p.Type(), nil) == "io.Writer" {
				st.humanVars[p] = true
			}
		}
	}
}

func (st *state) propagateCompositeStreams(lit *ast.CompositeLit, fieldArgs map[fieldArgKey]bool) bool {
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
		var fid fieldID
		var val ast.Expr
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			fid, val = fieldID{typeName: tn, field: key.Name}, kv.Value
		} else if i < u.NumFields() {
			fid, val = fieldID{typeName: tn, field: u.Field(i).Name()}, elt
		} else {
			continue
		}
		if tn == nil {
			fid.anon = u
		}
		if !st.humanFields[fid] && st.isHumanStream(val) {
			st.humanFields[fid] = true
			changed = true
		}
		if st.markFieldFuncLit(fid, val, fieldArgs) {
			changed = true
		}
	}
	return changed
}

func (st *state) propagateCallStreams(call *ast.CallExpr, fieldArgs map[fieldArgKey]bool) bool {
	changed := false
	fn := calledFunc(st.pass, call)
	// Seed writers explicitly bound as CLI stdout/stderr or command.Output.
	if len(call.Args) == 1 && (isPkgFunc(fn, commandPkg, "NewOutput") ||
		isMethodOn(fn, cobraPkg, "Command", "SetOut") ||
		isMethodOn(fn, cobraPkg, "Command", "SetErr")) {
		if obj := identOf(st.pass, call.Args[0]); obj != nil && !st.humanVars[obj] {
			st.humanVars[obj] = true
			changed = true
		}
	}
	// The writer that tui.Output styles is a human stream too, as a field
	// that a later method writes to.
	if isPkgFunc(fn, tuiPkg, "Output") && len(call.Args) == 2 {
		if obj := identOf(st.pass, call.Args[0]); obj != nil && !st.humanVars[obj] {
			st.humanVars[obj] = true
			changed = true
		}
		if sel, ok := ast.Unparen(call.Args[0]).(*ast.SelectorExpr); ok {
			if fid, ok := st.selectorFieldID(sel); ok && !st.humanFields[fid] {
				st.humanFields[fid] = true
				changed = true
			}
		}
	}
	if fn != nil {
		if params := st.funcParams[fn]; len(params) > 0 {
			offset := 0
			if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
				if selection, ok := st.pass.TypesInfo.Selections[sel]; ok && selection.Kind() == types.MethodExpr {
					offset = 1
				}
			}
			for i, arg := range call.Args {
				pi := i - offset
				if pi >= 0 && pi < len(params) && !st.humanVars[params[pi]] && st.isHumanStream(arg) {
					st.humanVars[params[pi]] = true
					changed = true
				}
			}
		}
		return changed
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if fid, ok := st.selectorFieldID(sel); ok {
			for i, arg := range call.Args {
				if st.isHumanStream(arg) && !fieldArgs[fieldArgKey{fid, i}] {
					fieldArgs[fieldArgKey{fid, i}] = true
					changed = true
				}
			}
		}
		return changed
	}
	if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok {
		params := funcLitParams(st.pass, lit)
		for i, arg := range call.Args {
			if i < len(params) && params[i] != nil && !st.humanVars[params[i]] && st.isHumanStream(arg) {
				st.humanVars[params[i]] = true
				changed = true
			}
		}
	}
	return changed
}

func (st *state) markFieldFuncLit(fid fieldID, expr ast.Expr, fieldArgs map[fieldArgKey]bool) bool {
	lit, ok := ast.Unparen(expr).(*ast.FuncLit)
	if !ok {
		return false
	}
	changed := false
	for i, obj := range funcLitParams(st.pass, lit) {
		if obj != nil && !st.humanVars[obj] && fieldArgs[fieldArgKey{fid, i}] {
			st.humanVars[obj] = true
			changed = true
		}
	}
	return changed
}

func funcLitParams(pass *analysis.Pass, lit *ast.FuncLit) []types.Object {
	if lit == nil || lit.Type.Params == nil {
		return nil
	}
	var out []types.Object
	for _, field := range lit.Type.Params.List {
		if len(field.Names) == 0 {
			out = append(out, nil)
			continue
		}
		for _, name := range field.Names {
			out = append(out, pass.TypesInfo.Defs[name])
		}
	}
	return out
}

// isHumanStream reports whether expr writes to a human-facing output stream.
func (st *state) isHumanStream(expr ast.Expr) bool {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		obj := st.pass.TypesInfo.ObjectOf(e)
		if obj == nil {
			return false
		}
		if st.humanVars[obj] {
			return true
		}
		if tn := namedTypeObj(obj.Type()); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == commandPkg && tn.Name() == "Output" {
			return true
		}
		return false
	case *ast.SelectorExpr:
		obj := st.pass.TypesInfo.ObjectOf(e.Sel)
		if obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "os" && (obj.Name() == "Stdout" || obj.Name() == "Stderr") {
			return true
		}
		if tn := namedTypeObj(st.pass.TypesInfo.TypeOf(e.X)); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == providerPkg && tn.Name() == "Call" {
			return e.Sel.Name == "Stdout" || e.Sel.Name == "Stderr"
		}
		if tn := namedTypeObj(st.pass.TypesInfo.TypeOf(e)); tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == commandPkg && tn.Name() == "Output" {
			return true
		}
		if fid, ok := st.selectorFieldID(e); ok && st.humanFields[fid] {
			return true
		}
		if obj != nil && st.humanVars[obj] {
			return true
		}
		return false
	case *ast.CallExpr:
		fn := calledFunc(st.pass, e)
		if isPkgFunc(fn, tuiPkg, "Output") || isPkgFunc(fn, commandPkg, "NewOutput") {
			return true
		}
		if isMethodOn(fn, cobraPkg, "Command", "OutOrStdout") || isMethodOn(fn, cobraPkg, "Command", "ErrOrStderr") {
			return true
		}
		if len(e.Args) == 1 && st.pass.TypesInfo.Types[e.Fun].IsType() {
			return st.isHumanStream(e.Args[0])
		}
		return false
	}
	return false
}
