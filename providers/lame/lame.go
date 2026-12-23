// Package lame provides bounded local LAME audio conversion commands.
package lame

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/lame/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the LAME commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"lame encode": encode, "lame decode": decode, "lame genre list": genres,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.ConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, "LAME_OUTPUT_CONFLICT", "lame.error.conflict", "lame.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var invalidMedia *client.InvalidMediaError
	if errors.As(err, &invalidMedia) {
		return provider.Fail(call, "LAME_INVALID_MEDIA", "lame.error.media", "lame.hint.media", fields{"Path": provider.Display(invalidMedia.Path)})
	}
	var invalid *client.InvalidError
	if errors.As(err, &invalid) {
		return provider.Fail(call, contract.UsageInvalid, "lame.error.invalid", "lame.hint.invalid", nil)
	}
	return provider.Fail(call, contract.Runtime, "lame.error.runtime", "lame.hint.runtime", nil)
}

func encode(ctx context.Context, call provider.Call) contract.Outcome {
	return convert(ctx, call, false)
}

func decode(ctx context.Context, call provider.Call) contract.Outcome {
	return convert(ctx, call, true)
}

func convert(ctx context.Context, call provider.Call, decoding bool) contract.Outcome {
	input, output := "", ""
	if len(call.Args) > 0 {
		input = call.Args[0]
	}
	if len(call.Args) > 1 {
		output = call.Args[1]
	}
	quality, bitrate := call.Flags["quality"], call.Flags["bitrate"]
	dryRun := call.Flags["dry-run"] == "true"
	force := call.Flags["force"] == "true"
	req := client.Request{Input: input, Output: output, Decode: decoding, Quality: quality, Bitrate: bitrate, DryRun: dryRun, Force: force}
	res, err := (client.Client{Manifest: manifest}).Convert(ctx, call, req)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !dryRun && !force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = (client.Client{Manifest: manifest}).Convert(ctx, call, req)
	}
	if err != nil {
		return failure(call, err)
	}
	if dryRun {
		return contract.Outcome{Data: fields{"dry_run": true, "input": res.Input, "output": res.Output, "pending_checks": provider.PendingWrite(call.Printer, res.Overwrite)}}
	}
	provider.PrintLine(call, call.Printer.T("lame.text.done", fields{"Output": provider.Display(res.Output), "Size": call.Printer.Size(res.Bytes)}))
	return contract.Outcome{Data: fields{"input": res.Input, "output": res.Output, "bytes_written": res.Bytes}}
}

func genres(ctx context.Context, call provider.Call) contract.Outcome {
	items, err := (client.Client{Manifest: manifest}).Genres(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("lame.text.genres", fields{"Count": len(items)}))
	return contract.Outcome{Data: fields{"count": len(items), "genres": items}}
}
