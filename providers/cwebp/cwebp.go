// Package cwebp provides local WebP encoding commands.
package cwebp

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/cwebp/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the cwebp commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"cwebp encode": handle, "cwebp estimate": handle, "cwebp dump": handle, "cwebp map": handle, "cwebp psnr": handle, "cwebp ssim": handle, "cwebp lsim": handle,
}}

type fields = map[string]any

func api() client.Client { return client.Client{Manifest: manifest} }

func stopped(call provider.Call, signal contract.Signal) contract.Outcome {
	code, key := contract.Interrupted, "wrap.interrupted"
	if signal == contract.Terminate {
		code, key = contract.Terminated, "wrap.terminated"
	}
	out := provider.Fail(call, code, key, "outcome.check_hint", fields{"Input": provider.DisplayPath(at(call.Args, 0))})
	out.Signal = signal
	return out
}

func failure(ctx context.Context, call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var media *client.InvalidMediaError

	var invalid *client.InvalidError
	if signal := client.Interruption(ctx, err); signal != contract.NoSignal {
		return stopped(call, signal)
	}
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "cwebp.error.conflict", "cwebp.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &media):
		return provider.Fail(call, client.CodeInvalidMedia, "cwebp.error.media", "cwebp.hint.media", fields{"Path": provider.Display(media.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "cwebp.error.invalid", "cwebp.hint.invalid", nil)
	}
	return provider.Fail(call, contract.Runtime, "cwebp.error.runtime", "cwebp.hint.runtime", nil)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	verb := strings.TrimPrefix(call.Path, "cwebp ")
	input := at(call.Args, 0)
	if verb != "encode" && verb != "dump" {
		result, err := api().Measure(ctx, call, verb, input, at(call.Args, 1))
		if err != nil {
			return failure(ctx, call, err)
		}
		data := fields{"input": input}
		switch verb {
		case "map":
			data["rows"], data["blocks"] = result.Rows, result.Blocks
			provider.PrintLine(call, call.Printer.T("cwebp.text.map", fields{"Value": result.Blocks}))
		case "estimate":
			data["bytes"], data["psnr"] = result.Bytes, result.Total
			provider.PrintLine(call, call.Printer.T("cwebp.text.estimate", fields{"Size": call.Printer.Size(result.Bytes), "Value": result.Total}))
		default:
			data["total"] = result.Total
			provider.PrintLine(call, call.Printer.T("cwebp.text.metric", fields{"Metric": strings.ToUpper(verb), "Value": result.Total}))
		}
		return contract.Outcome{Data: data}
	}
	req := client.Request{Input: input, Output: at(call.Args, 1), Dump: verb == "dump", DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true"}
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
		return failure(ctx, call, err)
	}
	data := fields{"input": res.Input, "output": res.Output}
	names := fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.Bytes)}
	if req.DryRun {
		data["dry_run"] = true
		key := "cwebp.text.plan"
		var checks []provider.PendingCheck
		if req.Dump {
			key = "cwebp.text.dump-plan"
			checks = append(checks, provider.PendingCheck{ID: "pgm.planes", Message: call.Printer.T("cwebp.pending.planes")})
		} else {
			checks = append(checks, provider.PendingCheck{ID: "webp.decode", Message: call.Printer.T("cwebp.pending.decode")})
			if res.VerifyPixels {
				checks = append(checks, provider.PendingCheck{ID: "png.pixels", Message: call.Printer.T("cwebp.pending.pixels")})
			}
		}
		data["pending_checks"] = provider.PendingWriteWith(call.Printer, res.Overwrite, checks...)
		provider.PrintLine(call, call.Printer.T(key, names))
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("cwebp.text.done", names))
	data["bytes_written"] = res.Bytes
	return contract.Outcome{Data: data}
}
