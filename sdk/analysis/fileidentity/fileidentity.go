// Package fileidentity detects file comparisons that overlook changes in place.
package fileidentity

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports partial comparisons of the same pair of file observations.
var Analyzer = &analysis.Analyzer{Name: "fileidentity", Doc: "use platform.Unchanged to include change time when comparing file observations", Run: run}

func run(pass *analysis.Pass) (any, error) {
	if pass.Pkg.Path() == "github.com/pascalandy/nicely/sdk/platform" {
		return nil, nil
	}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		reasons := map[int]bool{}
		for _, group := range file.Comments {
			for _, c := range group.List {
				if reason, ok := strings.CutPrefix(c.Text, "// fileidentity:"); ok && strings.TrimSpace(reason) != "" {
					reasons[pass.Fset.Position(c.End()).Line+1] = true
				}
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch fn := n.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					check(pass, fn.Body, reasons)
				}
			case *ast.FuncLit:
				check(pass, fn.Body, reasons)
			}
			return true
		})
	}
	return nil, nil
}

type observation struct {
	base    types.Object
	version token.Pos
	path    string
}
type (
	pair   struct{ a, b observation }
	checks struct {
		first                          token.Pos
		identity, size, mode, modified bool
	}
)

type metadataValue struct {
	file observation
	kind string
}

type scope struct {
	info    *types.Info
	aliases map[types.Object]ast.Expr
	values  map[types.Object]observation
	saved   map[types.Object]metadataValue
	pairs   map[pair]*checks
}

func check(pass *analysis.Pass, body *ast.BlockStmt, reasons map[int]bool) {
	s := scope{pass.TypesInfo, map[types.Object]ast.Expr{}, map[types.Object]observation{}, map[types.Object]metadataValue{}, map[pair]*checks{}}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			s.assign(x.Lhs, x.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(x.Names))
			for i, id := range x.Names {
				lhs[i] = id
			}
			s.assign(lhs, x.Values)
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				s.metadata(x.Pos(), x.X, x.Y)
			}
		case *ast.CallExpr:
			fun := s.resolve(x.Fun)
			if len(x.Args) == 2 && s.function(fun, "os", "SameFile") {
				s.record(x.Pos(), x.Args[0], x.Args[1], "SameFile")
			}
			if sel, ok := fun.(*ast.SelectorExpr); ok && len(x.Args) == 1 && s.function(sel, "time", "Equal") {
				s.metadata(x.Pos(), sel.X, x.Args[0])
			}
		}
		return true
	})
	for _, c := range s.pairs {
		if c.identity && (c.size || c.mode || c.modified) || c.size && c.modified {
			if !reasons[pass.Fset.Position(c.first).Line] {
				pass.Reportf(c.first, "use platform.Unchanged to detect edits that preserve size and modification time")
			}
		}
	}
}

func (s scope) resolve(e ast.Expr) ast.Expr {
	// Reassignment can create a cycle among the recorded expressions.
	for range len(s.aliases) {
		e = ast.Unparen(e)
		id, ok := e.(*ast.Ident)
		if !ok {
			return e
		}
		next := s.aliases[s.info.ObjectOf(id)]
		if next == nil {
			return e
		}
		e = next
	}
	return ast.Unparen(e)
}

func (s scope) function(e ast.Expr, pkg, name string) bool {
	var id *ast.Ident
	switch x := e.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return false
	}
	fn, ok := s.info.Uses[id].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == pkg && fn.Name() == name
}

func (s scope) method(e ast.Expr) *ast.SelectorExpr {
	call, ok := s.resolve(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return nil
	}
	sel, _ := s.resolve(call.Fun).(*ast.SelectorExpr)
	return sel
}

func (s scope) field(e ast.Expr) (ast.Expr, string) {
	sel := s.method(e)
	if sel == nil {
		return nil, ""
	}
	if s.function(sel, "io/fs", "Perm") || s.function(sel, "time", "UnixNano") || s.function(sel, "time", "UnixMicro") || s.function(sel, "time", "UnixMilli") || s.function(sel, "time", "Unix") {
		sel = s.method(sel.X)
	}
	if sel == nil || !s.function(sel, "io/fs", sel.Sel.Name) {
		return nil, ""
	}
	switch sel.Sel.Name {
	case "Size", "Mode", "ModTime":
		return sel.X, sel.Sel.Name
	}
	return nil, ""
}

func (s scope) readMetadata(e ast.Expr) metadataValue {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		return s.saved[s.info.ObjectOf(id)]
	}
	receiver, kind := s.field(e)
	if receiver == nil {
		return metadataValue{}
	}
	return metadataValue{s.key(receiver), kind}
}

func (s scope) metadata(pos token.Pos, x, y ast.Expr) {
	a := s.readMetadata(x)
	if a.kind == "" {
		return
	}
	if b := s.readMetadata(y); a.kind == b.kind {
		s.compare(pos, a.file, b.file, a.kind)
	}
}

// Capture every right-hand observation before rebinding any left-hand name.
// In particular, old := info retains the first observation after info is reassigned.
func (s scope) assign(lhs, rhs []ast.Expr) {
	keys := make([]observation, len(lhs))
	fields := make([]metadataValue, len(lhs))
	if len(lhs) == len(rhs) {
		for i, e := range rhs {
			keys[i] = s.key(e)
			fields[i] = s.readMetadata(e)
		}
	}
	for i, e := range lhs {
		id, ok := e.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		obj := s.info.ObjectOf(id)
		delete(s.aliases, obj)
		if len(lhs) == len(rhs) {
			s.aliases[obj] = rhs[i]
		}
		if keys[i].base == nil {
			keys[i] = observation{base: obj, version: id.Pos()}
		}
		s.values[obj] = keys[i]
		s.saved[obj] = fields[i]
	}
}

func (s scope) key(e ast.Expr) observation {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		obj := s.info.ObjectOf(x)
		if k, ok := s.values[obj]; ok {
			return k
		}
		return observation{base: obj}
	case *ast.SelectorExpr:
		k := s.key(x.X)
		k.path += "." + x.Sel.Name
		return k
	case *ast.IndexExpr:
		k := s.key(x.X)
		k.path += "[" + types.ExprString(x.Index) + "]"
		return k
	}
	return observation{}
}

func (s scope) record(pos token.Pos, x, y ast.Expr, kind string) {
	s.compare(pos, s.key(x), s.key(y), kind)
}

func (s scope) compare(pos token.Pos, a, b observation, kind string) {
	if a.base == nil || b.base == nil || a == b {
		return
	}
	c := s.pairs[pair{a, b}]
	if c == nil {
		c = s.pairs[pair{b, a}]
	}
	if c == nil {
		c = &checks{first: pos}
		s.pairs[pair{a, b}] = c
	}
	switch kind {
	case "SameFile":
		c.identity = true
	case "Size":
		c.size = true
	case "Mode":
		c.mode = true
	case "ModTime":
		c.modified = true
	}
}
