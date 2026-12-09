// Package sharedstream refuses two different writers that send both streams
// of one child process to the same destination, as Analyzers in contract.md
// defines. os/exec copies each stream in a goroutine of its own unless both
// fields hold the same writer, and sdk/runner does the same. Two writers that
// share a bytes.Buffer then write it at once, and the buffer panics, as #564
// found in sdk/providerrepo/signoff_replay.go.
//
// The rule reads the Stdout and Stderr fields of exec.Cmd and runner.Program.
// It reads struct literals, and assignments within one function. It reads
// production files only, as the other rules do. A destination is a variable,
// a field, or the operand of &, reached directly or through io.MultiWriter.
// An *os.File is safe for concurrent use, so it may appear in both. The rule
// follows no variable, so `w := io.MultiWriter(&b, log)` then
// `Stdout: w, Stderr: &b` passes.
package sharedstream

import (
	"go/ast"
	"go/types"
	"slices"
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

// streams holds the writer expressions given to the Stdout and Stderr of
// one child, by field name.
type streams map[string]ast.Expr

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CompositeLit:
				if isChild(pass.TypesInfo.TypeOf(node)) {
					found := streams{}
					for _, element := range node.Elts {
						if pair, ok := element.(*ast.KeyValueExpr); ok {
							if key, ok := pair.Key.(*ast.Ident); ok && isStream(key.Name) {
								found[key.Name] = pair.Value
							}
						}
					}
					check(pass, found)
				}
			case *ast.FuncDecl:
				if node.Body != nil {
					assignments(pass, node.Body)
				}
				return true
			case *ast.FuncLit:
				assignments(pass, node.Body)
			}
			return true
		})
	}
	return nil, nil
}

// assignments pairs the stream fields that statements of body assign on the
// same child, such as cmd.Stdout, cmd.Stderr = a, b. A later assignment of a
// field replaces an earlier one.
func assignments(pass *analysis.Pass, body *ast.BlockStmt) {
	children := map[string]streams{}
	var order []string
	ast.Inspect(body, func(node ast.Node) bool {
		if _, nested := node.(*ast.FuncLit); nested {
			return false // its own call of assignments reads it
		}
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != len(assign.Rhs) {
			return true
		}
		for i, target := range assign.Lhs {
			selector, ok := ast.Unparen(target).(*ast.SelectorExpr)
			if !ok || !isStream(selector.Sel.Name) || !isChild(pass.TypesInfo.TypeOf(selector.X)) {
				continue
			}
			child := types.ExprString(selector.X)
			if children[child] == nil {
				children[child] = streams{}
				order = append(order, child)
			}
			children[child][selector.Sel.Name] = assign.Rhs[i]
		}
		return true
	})
	for _, child := range order {
		check(pass, children[child])
	}
}

// check reports the Stderr writer when it differs from the Stdout writer and
// both reach a destination that is not safe for concurrent use.
func check(pass *analysis.Pass, found streams) {
	out, err := found["Stdout"], found["Stderr"]
	if out == nil || err == nil || sameValue(out, err) {
		return
	}
	theirs := destinations(pass, err)
	for _, mine := range destinations(pass, out) {
		if slices.Contains(theirs, mine) {
			pass.Reportf(err.Pos(), "Stdout and Stderr reach %s through two writers, which two goroutines write at once; give both streams one writer value, as os/exec and sdk/runner serialize only that", mine)
			return
		}
	}
}

// destinations lists the writers that value writes to, by their expression,
// leaving out each *os.File.
func destinations(pass *analysis.Pass, value ast.Expr) []string {
	switch value := ast.Unparen(value).(type) {
	case *ast.CallExpr:
		if !isMultiWriter(pass, value.Fun) {
			return nil
		}
		var all []string
		for _, arg := range value.Args {
			all = append(all, destinations(pass, arg)...)
		}
		return all
	case *ast.UnaryExpr:
		return destinations(pass, value.X)
	case *ast.Ident, *ast.SelectorExpr:
		if isFile(pass.TypesInfo.TypeOf(value)) {
			return nil
		}
		return []string{types.ExprString(value)}
	}
	return nil
}

// sameValue reports whether a and b name the same writer value: the same
// variable or field, or its address. Two calls are two values, even with the
// same text, as io.MultiWriter(&b, log) twice is.
func sameValue(a, b ast.Expr) bool {
	a, b = ast.Unparen(a), ast.Unparen(b)
	if x, ok := a.(*ast.UnaryExpr); ok {
		y, ok := b.(*ast.UnaryExpr)
		if !ok || x.Op != y.Op {
			return false
		}
		a, b = ast.Unparen(x.X), ast.Unparen(y.X)
	}
	switch a.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return types.ExprString(a) == types.ExprString(b)
	}
	return false
}

func isStream(name string) bool { return name == "Stdout" || name == "Stderr" }

// isChild reports whether t, or what it points to, is exec.Cmd or
// runner.Program.
func isChild(t types.Type) bool {
	if pointer, ok := t.(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	switch named.Obj().Pkg().Path() + "." + named.Obj().Name() {
	case "os/exec.Cmd", runnerPath + ".Program":
		return true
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

func isMultiWriter(pass *analysis.Pass, fun ast.Expr) bool {
	selector, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	object := pass.TypesInfo.ObjectOf(selector.Sel)
	return object != nil && object.Pkg() != nil && object.Pkg().Path() == "io" && object.Name() == "MultiWriter"
}
