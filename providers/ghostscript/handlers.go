package ghostscript

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func handleRenderPage(ctx context.Context, call provider.Call) contract.Outcome {
	format, err := parseFormat(call)
	if err != nil {
		return mapError(call, err)
	}
	page, err := intFlag(call, "page", 1)
	if err != nil {
		return mapError(call, err)
	}
	resolution, err := intFlag(call, "resolution", client.DefaultResolution)
	if err != nil {
		return mapError(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	req := client.RenderRequest{
		Input:      argAt(call.Args, 0),
		Output:     argAt(call.Args, 1),
		Format:     format,
		Page:       page,
		Resolution: resolution,
		Force:      call.Flags["force"] == "true",
		DryRun:     dryRun,
	}
	c := newClient()
	res, err := c.Render(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Render(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("ghostscript.text.render_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{
			Data: fields{
				"dry_run":        true,
				"input":          res.Input,
				"output":         res.Output,
				"format":         string(res.Format),
				"page":           res.Page,
				"resolution":     res.Resolution,
				"overwrite":      res.Overwrite,
				"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
			},
		}
	}
	provider.PrintLine(call, call.Printer.T("ghostscript.text.render_done", fields{
		"Input":  provider.Display(res.Input),
		"Output": provider.Display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{
		Data: fields{
			"input":         res.Input,
			"output":        res.Output,
			"format":        string(res.Format),
			"page":          res.Page,
			"resolution":    res.Resolution,
			"width":         res.Width,
			"height":        res.Height,
			"bytes_written": res.BytesWritten,
		},
	}
}

func handleRewritePDF(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.RewriteRequest{
		Input:    argAt(call.Args, 0),
		Output:   argAt(call.Args, 1),
		Settings: parseSettings(call),
		Force:    call.Flags["force"] == "true",
		DryRun:   dryRun,
	}
	c := newClient()
	res, err := c.Rewrite(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Rewrite(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("ghostscript.text.rewrite_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{
			Data: fields{
				"dry_run":        true,
				"input":          res.Input,
				"output":         res.Output,
				"settings":       res.Settings,
				"overwrite":      res.Overwrite,
				"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
			},
		}
	}
	provider.PrintLine(call, call.Printer.T("ghostscript.text.rewrite_done", fields{
		"Input":  provider.Display(res.Input),
		"Output": provider.Display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{
		Data: fields{
			"input":         res.Input,
			"output":        res.Output,
			"settings":      res.Settings,
			"bytes_written": res.BytesWritten,
		},
	}
}

func handleExtractText(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.ExtractRequest{
		Input:  argAt(call.Args, 0),
		Output: argAt(call.Args, 1),
		Force:  call.Flags["force"] == "true",
		DryRun: dryRun,
	}
	c := newClient()
	res, err := c.ExtractText(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.ExtractText(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("ghostscript.text.extract_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{
			Data: fields{
				"dry_run":        true,
				"input":          res.Input,
				"output":         res.Output,
				"overwrite":      res.Overwrite,
				"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
			},
		}
	}
	provider.PrintLine(call, call.Printer.T("ghostscript.text.extract_done", fields{
		"Input":  provider.Display(res.Input),
		"Output": provider.Display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{
		Data: fields{
			"input":         res.Input,
			"output":        res.Output,
			"bytes_written": res.BytesWritten,
		},
	}
}

func handleValidateDocument(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Validate(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("ghostscript.text.validate_ok", fields{"Input": provider.Display(res.Input)}))
	return contract.Outcome{Data: fields{"input": res.Input, "valid": res.Valid}}
}
