package client

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// CheckProgram verifies a required program before running or planning.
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
		problem.Message = c.call.Printer.T("subliminal.error.prerequisite", map[string]any{"Program": name})
		if requirement.Version != "" {
			problem.Hint = c.call.Printer.T("subliminal.hint.prerequisite_version", map[string]any{
				"Program": name, "Version": requirement.Version,
			})
		} else {
			problem.Hint = c.call.Printer.T("subliminal.hint.prerequisite", map[string]any{"Program": name})
		}
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}

// DefaultCacheDir returns platformdirs' default subliminal cache directory.
func DefaultCacheDir() (string, error) {
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Caches", "subliminal"), nil
	}
	if xdg := os.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "subliminal"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "subliminal"), nil
}

// DefaultConfigPath returns platformdirs' default subliminal TOML config path.
func DefaultConfigPath() string {
	if env := os.Getenv("SUBLIMINAL_CONFIG"); env != "" {
		if expanded, err := expandHomePath(env); err == nil {
			return expanded
		}
		return env
	}
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", "subliminal", "subliminal.toml")
		}
		return ""
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "subliminal", "subliminal.toml")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "subliminal", "subliminal.toml")
	}
	return ""
}
