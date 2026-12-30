// Package ffsubsync synchronizes local subtitles.
package ffsubsync

import (
	"context"
	"embed"
	"errors"
	"os"

	"github.com/pascalandy/nicely/providers/ffsubsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers each operation with the same validation and publication path.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ffsubsync sync":        handle,
		"ffsubsync auto-detect": handle,
		"ffsubsync overwrite":   handle,
		"ffsubsync merge":       handle,
		"ffsubsync offset":      handle,
		"ffsubsync extract":     handle,
		"ffsubsync serialize":   handle,
		"ffsubsync test-case":   handle,
	},
}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, err := client.Plan(c)
	if err != nil {
		return failure(c, err)
	}
	output := r.Output.Path
	text := map[string]any{"Path": provider.Display(output)}
	if c.Flags["dry-run"] == "true" {
		if problem := r.Check(ctx, c, manifest); problem != nil {
			return *problem
		}
		var extra []provider.PendingCheck
		if r.Media {
			extra = append(extra, provider.PendingCheck{ID: "media.decode", Message: c.Printer.T("ffsubsync.media", nil)})
		}
		provider.PrintLine(c, c.Printer.T("ffsubsync.plan", text))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": output, "overwrite": r.Output.Replace, "pending_checks": provider.PendingWriteWith(c.Printer, r.Output.Replace, extra...)}}
	}
	if r.Output.Replace && c.Flags["force"] != "true" {
		if ok, out := provider.ConfirmOverwrite(ctx, c, output); !ok {
			return out
		}
	}
	size, problem, err := r.Write(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	if err != nil {
		return failure(c, err)
	}
	provider.PrintLine(c, c.Printer.T("ffsubsync.done", text))
	return contract.Outcome{Data: map[string]any{"output": output, "bytes_written": size}}
}

func failure(c provider.Call, err error) contract.Outcome {
	switch {
	case errors.Is(err, client.ErrSibling):
		return provider.Fail(c, "FFSUBSYNC_INVALID_INPUT", "ffsubsync.sibling", "ffsubsync.choose", nil)
	case errors.Is(err, client.ErrMedia):
		return provider.Fail(c, contract.Runtime, "ffsubsync.scan", "ffsubsync.extractFirst", nil)
	case errors.Is(err, client.ErrResult):
		return provider.Fail(c, contract.Runtime, "ffsubsync.loss", "ffsubsync.recover", nil)
	case errors.Is(err, client.ErrInput):
		return provider.Fail(c, "FFSUBSYNC_INVALID_INPUT", "ffsubsync.invalid", "ffsubsync.fix", nil)
	case errors.Is(err, os.ErrInvalid):
		return provider.Fail(c, contract.UsageInvalid, "ffsubsync.usage", "ffsubsync.change", nil)
	case errors.Is(err, os.ErrExist):
		return provider.Fail(c, contract.ConfirmationRequired, "ffsubsync.occupied", "ffsubsync.change", nil)
	default:
		return provider.Fail(c, contract.Runtime, "ffsubsync.failed", "ffsubsync.retry", nil)
	}
}
