// Package darktable exports one photo with the darktable CLI.
package darktable

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/darktable-cli/client"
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

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"darktable cli export": export}}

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
		return provider.Fail(c, contract.UsageInvalid, "darktable-cli.invalid", "darktable-cli.fix", names)
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(c, "DARKTABLE_CLI_OUTPUT_CONFLICT", "darktable-cli.conflict", "darktable-cli.choose", names)
	case err != nil:
		return provider.Fail(c, contract.Runtime, "darktable-cli.failure", "darktable-cli.inspect", names)
	}
	if dry {
		pending := append(provider.PendingWrite(c.Printer, r.Overwrite), provider.PendingCheck{ID: "image.render", Message: c.Printer.T("darktable-cli.pending")})
		provider.PrintLine(c, c.Printer.T("darktable-cli.plan", names))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": r.Output, "pending_checks": pending}}
	}
	provider.PrintLine(c, c.Printer.T("darktable-cli.done", names))
	return contract.Outcome{Data: map[string]any{"output": r.Output, "width": r.Size.X, "height": r.Size.Y, "bytes_written": r.Bytes, "edited": r.XMP != "", "adobe_rgb": r.Adobe}}
}
