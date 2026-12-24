package fd

import (
	"context"
	"errors"
	"time"

	"github.com/pascalandy/nicely/providers/fd/client"
	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const defaultTimeout = 10 * time.Minute

// prepared is a command that Plan accepted, with its matches.
type prepared struct {
	query   client.Query
	found   client.Found
	timeout time.Duration
}

// prepare runs the same checks and the same search for a dry run and a run.
func prepare(ctx context.Context, call provider.Call, batch bool) (prepared, error) {
	p := prepared{timeout: defaultTimeout}
	var err error
	if p.query, err = query(call, call.Flags["pattern"], call.Lists["path"]); err != nil {
		return p, err
	}
	n, err := limit(call)
	if err != nil {
		return p, err
	}
	if value, given := call.Flags["timeout"]; given {
		var ok bool
		if p.timeout, ok = command.Duration(value); !ok {
			return p, invalid("timeout", value)
		}
	}
	p.found, err = newClient().Plan(ctx, call, p.query, call.Args, batch, n)
	return p, err
}

// plan answers a dry run, which starts no command of the caller.
func plan(call provider.Call, p prepared) contract.Outcome {
	provider.PrintLine(call, call.Printer.T("fd.text.dry_run", fields{"Command": provider.Display(call.Args[0])}))
	printLines(call, p.found.Values)
	data := report(call, p.found, len(p.found.Values))
	data["dry_run"], data["command"], data["matches"] = true, call.Args, p.found.Values
	data["pending_checks"] = []provider.PendingCheck{{ID: "fd.command", Message: call.Printer.T("fd.pending.command")}}
	return contract.Outcome{Data: data}
}

func handleExec(ctx context.Context, call provider.Call) contract.Outcome {
	p, err := prepare(ctx, call, false)
	if err != nil {
		return mapError(call, err)
	}
	if call.Flags["dry-run"] == "true" {
		return plan(call, p)
	}
	results := []contract.Item{}
	out := contract.Outcome{Effect: contract.UnknownEffect}
	for _, path := range p.found.Values {
		printed, err := newClient().Execute(ctx, call, path, call.Args, p.timeout)
		item := contract.Item{Data: fields{"path": path, "stdout": printed.Stdout, "stderr": printed.Stderr}}
		provider.PrintLine(call, line(path))
		show(call, printed)
		if err != nil {
			failure := mapError(call, err)
			item.Errors, out.Signal = failure.Errors, failure.Signal
			if out.Signal != contract.NoSignal && len(item.Errors) == 0 {
				item.Errors = provider.Fail(call, contract.Runtime, "fd.error.runtime", "fd.hint.runtime", nil).Errors
			}
		}
		results = append(results, item)
		if out.Signal != contract.NoSignal {
			break
		}
	}
	data := report(call, p.found, len(results))
	out.Data, out.Results = data, results
	return out
}

func handleExecBatch(ctx context.Context, call provider.Call) contract.Outcome {
	p, err := prepare(ctx, call, true)
	if err != nil {
		return mapError(call, err)
	}
	if call.Flags["dry-run"] == "true" {
		return plan(call, p)
	}
	var printed client.Printed
	if len(p.found.Values) > 0 {
		printed, err = newClient().ExecuteBatch(ctx, call, p.query, call.Args, p.timeout)
		show(call, printed)
	}
	var failed *client.Error
	if err != nil && !errors.As(err, &failed) {
		return mapError(call, err)
	}
	out := contract.Outcome{}
	if err != nil {
		out = mapError(call, err)
	}
	data := report(call, p.found, len(p.found.Values))
	data["ran"], data["stdout"], data["stderr"] = len(p.found.Values) > 0, printed.Stdout, printed.Stderr
	out.Data, out.Effect = data, contract.UnknownEffect
	return out
}

func show(call provider.Call, printed client.Printed) {
	for _, text := range []string{printed.Stdout, printed.Stderr} {
		if text != "" {
			provider.PrintLine(call, text)
		}
	}
}
