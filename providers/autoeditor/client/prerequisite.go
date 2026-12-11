package client

import (
	"context"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// CheckProgram verifies a declared prerequisite before planning or running work.
func (c *Client) CheckProgram(ctx context.Context, name string) error {
	env := map[string]string{"LC_ALL": "C", "NO_COLOR": "1"}
	if c.call != nil {
		if req, declared := c.call.Requirement(name); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, wrap.Program{
				Name: name, Args: req.ProbeArgs(), Env: env,
				Timeout: wrap.ProbeLimit, DiscardStdout: true,
			}, func(wrap.Ended) contract.Outcome {
				decoded = true
				return contract.Outcome{}
			})
			if !decoded {
				return &WrapOutcomeError{Outcome: outcome}
			}
			return nil
		}
	}
	var requirement contract.Requirement
	if len(c.manifest) != 0 {
		manifest, err := contract.ParseManifest(c.manifest, "")
		if err != nil {
			return err
		}
		requirement = manifest.Requirements[name]
	}
	found, err := runner.CheckProgram(ctx, name, requirement, runner.Environ(os.Environ(), env), wrap.ProbeLimit)
	if found.Signal != nil {
		return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return nil
	}
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		problem.Message = c.call.Printer.T("autoeditor.error.prerequisite", map[string]any{"Program": name})
		problem.Hint = c.call.Printer.T("autoeditor.hint.prerequisite", map[string]any{"Program": name, "Version": requirement.Version})
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}
