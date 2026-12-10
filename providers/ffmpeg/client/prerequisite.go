package client

import (
	"context"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// CheckProgram verifies ffmpeg before a write plan is returned.
func (c *Client) CheckProgram(ctx context.Context) error {
	env := map[string]string{"LC_ALL": "C"}
	if c.call != nil {
		if req, declared := c.call.Requirement("ffmpeg"); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, wrap.Program{
				Name: "ffmpeg", Args: req.ProbeArgs(), Env: env,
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

	// Direct handler calls lack the SDK program metadata.
	var requirement contract.Requirement
	if len(c.manifest) != 0 {
		manifest, err := contract.ParseManifest(c.manifest, "")
		if err != nil {
			return err
		}
		requirement = manifest.Requirements["ffmpeg"]
	}
	found, err := runner.CheckProgram(ctx, "ffmpeg", requirement, runner.Environ(os.Environ(), env), wrap.ProbeLimit)
	if found.Signal != nil {
		return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return nil
	}
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		problem.Message = c.call.Printer.T("ffmpeg.error.prerequisite")
		problem.Hint = c.call.Printer.T("ffmpeg.hint.prerequisite", map[string]any{"Version": requirement.Version})
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}
