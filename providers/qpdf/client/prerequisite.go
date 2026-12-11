package client

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// CheckProgram verifies qpdf before a write plan is returned.
func (c *Client) CheckProgram(ctx context.Context) error {
	env := map[string]string{"LC_ALL": "C"}
	if c.call != nil {
		if req, declared := c.call.Requirement("qpdf"); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, wrap.Program{
				Name: "qpdf", Args: req.ProbeArgs(), Env: env,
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

	// Direct handler calls lack the SDK's program metadata.
	requirement, err := fallbackRequirement(c.manifest)
	if err != nil {
		return err
	}
	found, err := runner.CheckProgram(ctx, "qpdf", requirement, runner.Environ(os.Environ(), env), wrap.ProbeLimit)
	if found.Signal != nil {
		return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return nil
	}
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		problem.Message = c.call.Printer.T("qpdf.error.prerequisite")
		problem.Hint = c.call.Printer.T("qpdf.hint.prerequisite", map[string]any{"Version": requirement.Version})
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), slices.Clone(found.Install)
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}

var fallbackRequirementCache struct {
	mu          sync.Mutex
	manifest    string
	requirement contract.Requirement
}

// fallbackRequirement caches one successful declaration, never a program check.
// Its maps and slices stay private and must not be changed.
func fallbackRequirement(data []byte) (contract.Requirement, error) {
	if len(data) == 0 {
		return contract.Requirement{}, nil
	}
	fallbackRequirementCache.mu.Lock()
	defer fallbackRequirementCache.mu.Unlock()
	if fallbackRequirementCache.manifest == string(data) {
		return fallbackRequirementCache.requirement, nil
	}
	// Own the key and parse the same snapshot, independent of the caller's buffer.
	key := string(data)
	manifest, err := contract.ParseManifest([]byte(key), "")
	if err != nil {
		return contract.Requirement{}, err
	}
	fallbackRequirementCache.manifest = key
	fallbackRequirementCache.requirement = manifest.Requirements["qpdf"]
	return fallbackRequirementCache.requirement, nil
}
