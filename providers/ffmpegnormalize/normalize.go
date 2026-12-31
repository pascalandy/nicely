// Package normalize exposes local loudness processing.
package normalize

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/providers/ffmpegnormalize/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the audio commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"ffmpegnormalize ebu": handle, "ffmpegnormalize peak": handle, "ffmpegnormalize rms": handle,
	"ffmpegnormalize preset": handle, "ffmpegnormalize album": handle, "ffmpegnormalize plan": handle, "ffmpegnormalize replaygain": handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, err := client.Prepare(strings.TrimPrefix(c.Path, "ffmpegnormalize "), c.Args, c.Flags)
	if err != nil {
		return invalid(c)
	}
	if problem := r.Check(ctx, c, manifest); problem != nil {
		return *problem
	}
	dry := c.Flags["dry-run"] == "true"
	data := map[string]any{"output": r.Output.Path, "mode": r.Mode, "setting": r.Setting, "tracks": len(r.Inputs)}
	message := "ffmpegnormalize.done"
	if dry || r.Mode == "plan" {
		message = "ffmpegnormalize.preview"
		if dry {
			data["dry_run"] = true
			data["overwrite"] = r.Occupied
			data["pending_checks"] = provider.PendingWriteWith(c.Printer, r.Occupied, provider.PendingCheck{
				ID:      "media.validate",
				Message: c.Printer.T("ffmpegnormalize.pending.media_validate"),
			})
		}
	}
	if !dry {
		if r.Occupied && r.Mode != "plan" && !r.Output.Replace {
			ok, denied := provider.ConfirmOverwrite(ctx, c, r.Output.Path)
			if !ok {
				return denied
			}
			r.Output.Replace = true
		}
		err = r.Run(ctx, c, manifest)
		var failure *client.Failure
		switch {
		case errors.As(err, &failure):
			return failure.Outcome
		case errors.Is(err, client.ErrInvalid):
			return invalid(c)
		case errors.Is(err, fs.ErrExist):
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(r.Output.Path)})
		case err != nil:
			return provider.Fail(c, contract.Runtime, "ffmpegnormalize.runtime", "ffmpegnormalize.retry", nil)
		}
	}
	if !dry {
		switch r.Mode {
		case "album":
			data["peak_span_db"] = r.Levels.Span
		case "replaygain":
			data["gain_q8"] = r.Levels.Gain256
		}
	}
	if !dry && r.Levels.Measured {
		data["mean_db"] = r.Levels.Mean
		data["peak_db"] = r.Levels.Peak
	}
	provider.PrintLine(c, c.Printer.T(message, map[string]any{"Output": provider.Display(r.Output.Path)}))
	return contract.Outcome{Data: data}
}

func invalid(c provider.Call) contract.Outcome {
	return provider.Fail(c, contract.UsageInvalid, "ffmpegnormalize.invalid", "ffmpegnormalize.hint", nil)
}
