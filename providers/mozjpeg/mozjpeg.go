// Package mozjpeg provides local JPEG commands.
package mozjpeg

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/mozjpeg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the mozjpeg commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"mozjpeg encode":    handle,
	"mozjpeg optimize":  handle,
	"mozjpeg rotate":    handle,
	"mozjpeg flip":      handle,
	"mozjpeg transpose": handle,
	"mozjpeg crop":      handle,
	"mozjpeg grayscale": handle,
	"mozjpeg wipe":      handle,
}}

type fields = map[string]any

func api() client.Client { return client.Client{Manifest: manifest} }

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var media *client.InvalidMediaError

	var invalid *client.InvalidError
	switch {
	case errors.As(err, new(*client.WrongProgramError)):
		return provider.Fail(call, contract.PrereqMissing, "mozjpeg.error.program", "mozjpeg.hint.program", nil)
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "mozjpeg.error.conflict", "mozjpeg.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &media):
		return provider.Fail(call, client.CodeInvalidMedia, "mozjpeg.error.media", "mozjpeg.hint.media", fields{"Path": provider.Display(media.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "mozjpeg.error.invalid", "mozjpeg.hint.invalid", nil)
	}
	return provider.Fail(call, contract.Runtime, "mozjpeg.error.runtime", "mozjpeg.hint.runtime", nil)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	verb := strings.TrimPrefix(call.Path, "mozjpeg ")
	input := at(call.Args, 0)
	req := client.Request{Input: input, Output: at(call.Args, 1), Verb: verb, Value: at(call.Args, 2), Quality: call.Flags["quality"], DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true"}
	run := api().Write
	res, err := run(ctx, call, req)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = run(ctx, call, req)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{"input": res.Input, "output": res.Output}
	names := fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.Bytes)}
	if req.DryRun {
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		key := "mozjpeg.text.plan"
		provider.PrintLine(call, call.Printer.T(key, names))
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("mozjpeg.text.done", names))
	data["bytes_written"] = res.Bytes
	data["crc32"] = res.CRC32
	return contract.Outcome{Data: data}
}
