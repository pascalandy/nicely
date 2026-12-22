package wrap

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
)

var (
	defaultPrinterOnce sync.Once
	defaultPrinterVal  *i18n.Printer
	manifestCache      sync.Map // map[string]contract.Manifest
)

func resolvePrinter(printer *i18n.Printer) *i18n.Printer {
	if printer != nil {
		return printer
	}
	defaultPrinterOnce.Do(func() {
		catalogs, err := i18n.Load(i18n.Locales())
		if err != nil {
			panic(err)
		}
		defaultPrinterVal = catalogs.Printer("en")
	})
	return defaultPrinterVal
}

func resolveRequirement(call provider.Call, manifest []byte, name string) (contract.Requirement, bool) {
	if r, ok := call.Requirement(name); ok {
		return r, true
	}
	if len(manifest) == 0 {
		return contract.Requirement{}, false
	}
	key := string(manifest)
	var parsed contract.Manifest
	if cached, ok := manifestCache.Load(key); ok {
		parsed = cached.(contract.Manifest)
	} else {
		var err error
		parsed, err = contract.ParseManifest(manifest, "")
		if err != nil {
			return contract.Requirement{}, false
		}
		manifestCache.Store(key, parsed)
	}
	if call.Path != "" {
		cmd, ok := parsed.Command(call.Path)
		if !ok || !slices.Contains(cmd.Requires.Bins, name) {
			return contract.Requirement{}, false
		}
		return parsed.Requirements[name], true
	}
	r, found := parsed.Requirements[name]
	return r, found
}

func sanitizedEnv(extra map[string]string) map[string]string {
	set := map[string]string{}
	for name, value := range extra {
		if !strings.HasSuffix(name, "_API_KEY") {
			set[name] = value
		}
	}
	return set
}

// Check verifies a declared program before planning or running a command.
// It uses the prerequisite rules of doctor without requesting service keys,
// so dry runs can call it directly. A nil call.Printer falls back to the
// SDK's English printer, and Program.Manifest resolves requirements when
// direct tests construct a Call outside provider.Main.
func Check(ctx context.Context, call provider.Call, p Program) (runner.ProgramCheck, *contract.Outcome) {
	printer := resolvePrinter(call.Printer)
	data := map[string]any{"Name": p.Name, "Path": call.Path, "Input": p.Input}
	r, declared := resolveRequirement(call, p.Manifest, p.Name)
	if !declared {
		out := runtime(printer.T("wrap.undeclared", data), printer)
		return runner.ProgramCheck{}, &out
	}
	env := runner.Environ(os.Environ(), sanitizedEnv(p.Env))
	work, probe := ctx, ProbeLimit
	if p.Timeout > 0 {
		var cancel context.CancelFunc
		work, cancel = context.WithTimeout(ctx, p.Timeout)
		defer cancel()
		probe = min(probe, p.Timeout)
	}
	found, problem := check(ctx, printer, p.Name, r, env, probe)
	switch {
	case found.Signal != nil:
		out := stopped(found.Signal, p.Input, printer)
		return found, &out
	case found.Verdict == runner.ProgramTimedOut && p.Timeout > 0 && expired(work):
		data["Timeout"] = printer.Duration(p.Timeout)
		out := runtime(printer.T(named("wrap.timeout", p.Input), data), printer)
		return found, &out
	case problem != nil:
		out := contract.Outcome{Errors: []contract.Problem{*problem}}
		return found, &out
	}
	return found, nil
}

// check checks the program with the rule of Required programs in
// core-spec.md. It returns what the check found, and the PREREQ_MISSING
// problem that stops the call, whose hint and next hold the install command
// of this machine. A signal and a found program give no problem. The
// caller decides if a probe that timed out used up the deadline of Timeout.
func check(ctx context.Context, printer *i18n.Printer, name string, r contract.Requirement, env []string, limit time.Duration) (runner.ProgramCheck, *contract.Problem) {
	found, err := runner.CheckProgram(ctx, name, r, env, limit)
	data := map[string]any{"Name": name, "Found": found.Version, "Version": r.Version, "Exit": found.Exit, "Probe": strings.Join(append([]string{name}, r.ProbeArgs()...), " ")}
	var message, hint string
	switch {
	case err != nil:
		data["Exit"] = -1
		message = printer.T("wrap.probe_failed", data)
	case found.Signal != nil, found.Verdict == runner.ProgramFound:
		return found, nil
	case found.Verdict == runner.ProgramMissing:
		message = printer.T("wrap.missing", data)
	case found.Verdict == runner.ProgramTooOld:
		message = printer.T("wrap.too_old", data)
	case found.Verdict == runner.ProgramProbeFailed:
		message = printer.T("wrap.probe_failed", data)
	case found.Verdict == runner.ProgramNoVersion:
		message = printer.T("wrap.no_version", data)
	default:
		// ProgramCheck.Failed leaves a probe that timed out to its caller.
		message, hint = printer.T("wrap.probe_timeout", data), printer.T("wrap.probe_timeout_hint", data)
	}
	problem := contract.Problem{Code: contract.PrereqMissing, Message: message, Hint: cmp.Or(hint, printer.T("wrap.install", data))}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return found, &problem
}
