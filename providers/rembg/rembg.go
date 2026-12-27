// Package rembg provides local image cutouts and foreground masks.
package rembg

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/rembg/client"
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

// Provider registers the rembg command.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"rembg remove": run, "rembg mask": run, "rembg fine": run,
}}

type fields = map[string]any

func run(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.Request{Mask: call.Path == "rembg mask", Fine: call.Path == "rembg fine", Model: call.Flags["model"], DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true"}
	if len(call.Args) == 2 {
		r.Input, r.Output = call.Args[0], call.Args[1]
	}
	if r.Model == "" {
		r.Model = "models/u2netp.onnx"
	}
	res, err := client.Run(ctx, call, manifest, r)
	if errors.Is(err, fs.ErrExist) && !r.DryRun && !r.Force {
		ok, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
		if !ok {
			return denied
		}
		r.Force = true
		res, err = client.Run(ctx, call, manifest, r)
	}
	if err != nil {
		return refusal(call, err, r.Output)
	}
	data := fields{"input": r.Input, "output": r.Output, "model": r.Model, "width": res.Width, "height": res.Height, "mask": r.Mask, "fine": r.Fine}
	key := "rembg.done"
	if r.DryRun {
		key = "rembg.plan"
		data["dry_run"] = true
		data["pending_checks"] = append([]provider.PendingCheck{{ID: "rembg.inference", Message: call.Printer.T("rembg.pending")}}, provider.PendingWrite(call.Printer, res.Overwrite)...)
	} else {
		data["bytes_written"] = res.Bytes
		data["transparent_pixels"] = res.Transparent
		data["opaque_pixels"] = res.Opaque
	}
	provider.PrintLine(call, call.Printer.T(key, fields{"Output": provider.Display(r.Output)}))
	return contract.Outcome{Data: data}
}

func refusal(call provider.Call, err error, path string) contract.Outcome {
	var failure *client.Failure
	part, code := "runtime", contract.Runtime
	switch {
	case errors.As(err, &failure):
		if failure.Outcome != nil {
			return *failure.Outcome
		}
		part, path, code = failure.Part, failure.Path, contract.UsageInvalid
		if part == "model" {
			code = contract.PrereqMissing
		}
	case errors.Is(err, fs.ErrExist):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
	case errors.Is(err, platform.ErrOutputChanged):
		part, code = "conflict", "REMBG_OUTPUT_CONFLICT"
	}
	return provider.Fail(call, code, "rembg.error."+part, "rembg.hint."+part, fields{"Path": provider.Display(path)})
}
