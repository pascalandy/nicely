// Package shotscraper exposes local HTML rendering.
package shotscraper

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/shotscraper/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"shotscraper shot":          handle,
	"shotscraper crop":          handle,
	"shotscraper javascript":    handle,
	"shotscraper html":          handle,
	"shotscraper accessibility": handle,
	"shotscraper pdf":           handle,
	"shotscraper har":           handle,
	"shotscraper extract":       handle,
	"shotscraper requests":      handle,
	"shotscraper multi":         handle,
	"shotscraper mp4":           handle,
	"shotscraper video":         handle,
}}

var browser = client.Client{Disconnected: client.Disconnected}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	path := c.Args[1]
	dry := c.Flags["dry-run"] == "true"
	r, err := browser.Run(ctx, c, manifest, c.Flags["force"] == "true")
	if errors.Is(err, client.ErrOccupied) && !dry {
		yes, no := provider.ConfirmOverwrite(ctx, c, path)
		if !yes {
			return no
		}
		r, err = browser.Run(ctx, c, manifest, true)
	}
	var f *client.Failure
	switch {
	case errors.As(err, &f):
		return f.Outcome
	case errors.Is(err, client.ErrOccupied):
		return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
	case errors.Is(err, client.ErrUsage):
		return provider.Fail(c, contract.UsageInvalid, "shotscraper.invalid", "shotscraper.fix", nil)
	case err != nil:
		return provider.Fail(c, contract.Runtime, "shotscraper.failed", "shotscraper.inspect", nil)
	}
	data := fields{"output": path}
	key := "shotscraper.saved"
	if dry {
		key = "shotscraper.plan"
		checks := provider.PendingWrite(c.Printer, r.Overwrite)
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, r.Overwrite, append(checks, provider.PendingCheck{ID: "shotscraper.render", Message: c.Printer.T("shotscraper.pending")})
	} else {
		data["bytes_written"] = r.Bytes
	}
	provider.PrintLine(c, c.Printer.T(key, fields{"Output": provider.Display(path)}))
	return contract.Outcome{Data: data}
}
