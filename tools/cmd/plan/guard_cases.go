package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// guardHelpers names the kit function that each kind of guard file calls.
var guardHelpers = map[string]string{"writer": "CompetingWriter", "damage": "DamagedFile", "linked": "LinkedOutput", "private": "PrivateOutput", "results": "RequiresAll", "diagnostic": "Diagnostic"}

// guardCommands returns the commands that a guard file always checks.
// The coverage test and the limits of its baseline share it, so that they agree on what counts.
func guardCommands(kind string, src []byte) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), kind+"_guard_test.go", src, 0)
	if err != nil {
		return nil, err
	}
	imported := slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		return spec.Name == nil && spec.Path.Value == `"github.com/pascalandy/nicely/sdk/providertest"`
	})
	if !imported || stopsEarly(file, false) {
		return nil, nil
	}
	var commands []string
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || fn.Name.Name != "Test"+strings.ToUpper(kind[:1])+kind[1:]+"Guard" || stopsEarly(fn.Body, true) {
			continue
		}
		for _, stmt := range fn.Body.List {
			if command := guardCommand(stmt, guardHelpers[kind]); command != "" {
				commands = append(commands, command)
			}
		}
	}
	return commands, nil
}

// stopsEarly reports code that can end a guard before its checks, while the test still passes.
// With returns, it also reports a return of the guard itself, but not one of a function inside it.
func stopsEarly(node ast.Node, returns bool) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			// The file as a whole was already searched for skips inside functions.
			return !returns
		case *ast.ReturnStmt, *ast.BranchStmt:
			found = found || returns
		case *ast.SelectorExpr:
			// A helper can take t.Skip as a value, so any use counts. A verdict has an Exit field, so only os.Exit does.
			pkg, _ := n.X.(*ast.Ident)
			found = found || slices.Contains([]string{"Skip", "Skipf", "SkipNow", "Goexit"}, n.Sel.Name) ||
				n.Sel.Name == "Exit" && pkg != nil && pkg.Name == "os"
		}
		return !found
	})
	return found
}

func guardCommand(stmt ast.Stmt, helper string) string {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return ""
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 5 && (helper != "CompetingWriter" || len(call.Args) != 6) {
		return ""
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != helper {
		return ""
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok || pkg.Name != "providertest" {
		return ""
	}
	lit, ok := call.Args[2].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	command, _ := strconv.Unquote(lit.Value)
	return command
}
