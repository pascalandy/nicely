package pandoc

import (
	"context"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/pandoc/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func write(ctx context.Context, c provider.Call) contract.Outcome {
	job, problem := client.Plan(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	path := c.Flags["output"]
	data := map[string]any{"Path": provider.Display(path)}
	if job.Exists && c.Flags["force"] != "true" {
		if c.Flags["dry-run"] == "true" {
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", data)
		}
		if ok, out := provider.ConfirmOverwrite(ctx, c, path); !ok {
			return out
		}
	}
	if c.Flags["dry-run"] == "true" {
		if problem := job.Prepare(ctx, c); problem != nil {
			return *problem
		}
		provider.PrintLine(c, c.Printer.T("pandoc.plan", data))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": path, "overwrite": job.Exists, "pending_checks": provider.PendingWrite(c.Printer, job.Exists)}}
	}
	result, problem, err := job.Publish(ctx, c)
	if problem != nil {
		return *problem
	}
	if errors.Is(err, fs.ErrExist) || errors.Is(err, platform.ErrOutputChanged) {
		return provider.Fail(c, "PANDOC_OUTPUT_CONFLICT", "pandoc.conflict", "pandoc.retry", nil)
	}
	if err != nil {
		return provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
	}
	provider.PrintLine(c, c.Printer.T("pandoc.saved", data))
	return contract.Outcome{Data: result}
}
