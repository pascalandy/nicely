package migration

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

type entry struct {
	Job             string `json:"job"`
	Status          string `json:"historical_status"`
	Action          string `json:"action"`
	Reason          string `json:"reason,omitempty"`
	Pointer         string `json:"pointer,omitempty"`
	SHA256          string `json:"test_file_sha256,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Test            string `json:"test,omitempty"`
	Assertion       string `json:"candidate_assertion,omitempty"`
	AssertionSHA256 string `json:"candidate_sha256,omitempty"`
}

func inspect(name string, files fs.FS, job records.Job) entry {
	row := entry{Job: job.ID, Status: job.Status, Action: "excluded", Reason: job.Reason}
	if job.Reason != "" {
		return row
	}
	row.Pointer, row.Action, row.Kind = job.Evidence, "retest", "unresolved"
	path, number, _ := strings.Cut(job.Evidence, ":")
	path, ok := strings.CutPrefix(path, "providers/"+name+"/")
	line, err := strconv.Atoi(number)
	if err != nil || !ok || line < 1 || !fs.ValidPath(path) {
		return row
	}
	data, err := fs.ReadFile(files, path)
	if err != nil {
		return row
	}
	row.SHA256 = digest(data)
	lines := strings.Split(string(data), "\n")
	if line > len(lines) {
		return row
	}
	text := strings.TrimSpace(lines[line-1])
	switch text {
	case "":
		row.Kind = "blank"
		return row
	case "{", "}":
		row.Kind = "brace"
		return row
	}
	if _, marker, ok := strings.Cut(text, "// job: "); ok && marker != job.ID {
		return row
	}
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, data, parser.SkipObjectResolution)
	if err != nil {
		return row
	}
	// Only a direct assertion can suggest a candidate. The live contract defaults the result assertion ID to the job ID.
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}
		for node := range ast.Preorder(fn.Body) {
			expr := assertion(node)
			if expr == nil {
				continue
			}
			start, end := set.PositionFor(expr.Pos(), false), set.PositionFor(expr.End(), false)
			if start.Line <= line && line <= end.Line {
				row.Kind, row.Test, row.Assertion = "candidate", fn.Name.Name, job.ID
				row.AssertionSHA256 = digest(data[start.Offset:end.Offset])
				return row
			}
		}
	}
	return row
}

func assertion(node ast.Node) ast.Expr {
	if cond, ok := node.(*ast.IfStmt); ok && len(cond.Body.List) > 0 {
		switch callee(cond.Body.List[0]) {
		case "t.Fatal", "t.Fatalf", "t.Error", "t.Errorf":
			return cond.Cond
		}
	}
	if expr, ok := node.(*ast.ExprStmt); ok {
		name := callee(expr)
		switch name {
		case "liveEqual", "liveWidthsEqual", "assertListHas", "r.fail", "r.failEnv":
			return expr.X
		}
		if strings.HasPrefix(name, "liveAssert") {
			return expr.X
		}
	}
	return nil
}

func callee(stmt ast.Stmt) string {
	if expr, ok := stmt.(*ast.ExprStmt); ok {
		if call, ok := expr.X.(*ast.CallExpr); ok {
			return types.ExprString(call.Fun)
		}
	}
	return ""
}
