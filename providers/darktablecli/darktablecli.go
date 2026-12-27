// Package darktablecli exports one photo with the darktable CLI.
package darktablecli

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/darktablecli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"darktablecli export": export}}

func export(ctx context.Context, c provider.Call) contract.Outcome {
	r := client.Request{Input: c.Args[0], Output: c.Args[1]}
	dry := c.Flags["dry-run"] == "true"
	err := r.Export(ctx, c, manifest, c.Flags["force"] == "true")
	if errors.Is(err, client.ErrOccupied) && !dry {
		yes, denied := provider.ConfirmOverwrite(ctx, c, r.Output)
		if !yes {
			return denied
		}
		err = r.Export(ctx, c, manifest, true)
	}
	names := map[string]any{"Path": provider.Display(r.Output)}
	var problem *client.Problem
	switch {
	case errors.As(err, &problem):
		return problem.Outcome
	case errors.Is(err, client.ErrOccupied):
		return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", names)
	case errors.Is(err, client.ErrInvalid):
		return provider.Fail(c, contract.UsageInvalid, "darktablecli.invalid", "darktablecli.fix", names)
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(c, "DARKTABLECLI_OUTPUT_CONFLICT", "darktablecli.conflict", "darktablecli.choose", names)
	case err != nil:
		return provider.Fail(c, contract.Runtime, "darktablecli.failure", "darktablecli.inspect", names)
	}
	if dry {
		pending := append(provider.PendingWrite(c.Printer, r.Overwrite), provider.PendingCheck{ID: "image.render", Message: c.Printer.T("darktablecli.pending")})
		provider.PrintLine(c, c.Printer.T("darktablecli.plan", names))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": r.Output, "pending_checks": pending}}
	}
	provider.PrintLine(c, c.Printer.T("darktablecli.done", names))
	return contract.Outcome{Data: map[string]any{"output": r.Output, "width": r.Size.X, "height": r.Size.Y, "bytes_written": r.Bytes, "edited": r.XMP != "", "adobe_rgb": r.Adobe}}
}
