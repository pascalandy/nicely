// Package programcheck exercises program names without starting any child.
package programcheck

import (
	"context"
	"os"
	child "os/exec"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	w "github.com/pascalandy/nicely/sdk/wrap"
)

const tool = "constant"

func declarations(ctx context.Context) {
	p := w.Program{Name: "literal"}
	p.Name = "assignment"
	_ = p
	_ = w.Program{"positional", nil, nil, nil, 0, 0, false, nil, nil, ""}
	_ = w.Program{Name: tool}
	name := "variable"
	_ = w.Program{Name: name}
	var other string = "declared"
	_ = runner.Program{Path: other, Name: "argv-zero"}
	var r runner.Program
	r.Path = "runner-assignment"
	_ = r
	_ = runner.ProgramCheck{Path: "checked-result"}
	_, _ = child.LookPath("lookup")
	_ = runner.Program{Path: runner.Lookup("sha256sum", os.Getenv("PATH"))}
	_ = child.Command("command")
	_ = child.CommandContext(ctx, "context")
	_, _ = runner.CheckProgram(ctx, "probe", contract.Requirement{}, nil, 0)
	changed := "before"
	changed = "after"
	_ = w.Program{Name: changed}
	_ = struct{ Name string }{Name: "unrelated"}
}
