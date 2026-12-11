package client

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// DisplayCheck reports whether Linux display or xvfb-run prerequisites are satisfied.
type DisplayCheck struct {
	OK      bool
	Code    contract.Code
	MsgKey  string
	HintKey string
	Install []string
}

func needsHeadlessWrapper() bool {
	return runtime.GOOS == "linux" && os.Getenv("DISPLAY") == ""
}

// CheckPrograms verifies editly, ffmpeg, ffprobe, and conditional xvfb-run.
func (c *Client) CheckPrograms(ctx context.Context) (string, string, error) {
	editlyPath, err := c.checkOne(ctx, "editly", true)
	if err != nil {
		return "", "", err
	}
	if _, err := c.checkOne(ctx, "ffmpeg", true); err != nil {
		return "", "", err
	}
	if _, err := c.checkOne(ctx, "ffprobe", true); err != nil {
		return "", "", err
	}
	var xvfbPath string
	if needsHeadlessWrapper() {
		xvfbPath, err = c.checkOne(ctx, "xvfb-run", false)
		if err != nil {
			return "", "", err
		}
	}
	return editlyPath, xvfbPath, nil
}

// CheckDisplayStatus inspects X display availability or xvfb-run for editly status.
func (c *Client) CheckDisplayStatus(ctx context.Context) (DisplayCheck, error) {
	if runtime.GOOS != "linux" {
		return DisplayCheck{OK: true, MsgKey: "editly.status.display_non_linux"}, nil
	}
	if os.Getenv("DISPLAY") != "" {
		return DisplayCheck{OK: true, MsgKey: "editly.status.display_set"}, nil
	}
	req, err := c.requirement("xvfb-run")
	if err != nil {
		return DisplayCheck{}, err
	}
	found, err := runner.CheckProgram(ctx, "xvfb-run", req, runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"}), wrap.ProbeLimit)
	if err != nil {
		return DisplayCheck{}, err
	}
	if found.Signal != nil {
		return DisplayCheck{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if found.Verdict == runner.ProgramFound {
		return DisplayCheck{OK: true, MsgKey: "editly.status.xvfb_found"}, nil
	}
	return DisplayCheck{
		OK:      false,
		Code:    contract.PrereqMissing,
		MsgKey:  "editly.status.xvfb_missing",
		HintKey: "editly.hint.xvfb",
		Install: found.Install,
	}, nil
}

func (c *Client) checkOne(ctx context.Context, name string, probeVersion bool) (string, error) {
	env := runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"})
	req, err := c.requirement(name)
	if err != nil {
		return "", err
	}
	if !probeVersion {
		req.Version = ""
	}
	found, err := runner.CheckProgram(ctx, name, req, env, wrap.ProbeLimit)
	if found.Signal != nil {
		return "", &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return found.Path, nil
	}
	return "", c.prereqError(name, req, found)
}

func (c *Client) requirement(name string) (contract.Requirement, error) {
	if c.call != nil {
		if req, declared := c.call.Requirement(name); declared {
			return req, nil
		}
	}
	if len(c.manifest) != 0 {
		m, err := contract.ParseManifest(c.manifest, "")
		if err != nil {
			return contract.Requirement{}, err
		}
		if req, declared := m.Requirements[name]; declared {
			return req, nil
		}
	}
	return contract.Requirement{}, nil
}

func (c *Client) prereqError(name string, req contract.Requirement, found runner.ProgramCheck) error {
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		data := map[string]any{"Program": name, "Version": req.Version}
		problem.Message = c.call.Printer.T("editly.error.prerequisite", data)
		if name == "xvfb-run" {
			problem.Hint = c.call.Printer.T("editly.hint.xvfb", data)
		} else {
			problem.Hint = c.call.Printer.T("editly.hint.prerequisite", data)
		}
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}
