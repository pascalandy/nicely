// Package pngquant provides the local compression of PNG images to a palette.
package pngquant

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/pngquant/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the pngquant command.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"pngquant compress": compress,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var image *client.InvalidImageError
	var animated *client.AnimatedError
	var quality *client.QualityError
	var size *client.NotSmallerError
	var invalid *client.InvalidError
	path := func(p string) fields { return fields{"Path": provider.Display(p)} }
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", path(overwrite.Path))
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "pngquant.error.conflict", "pngquant.hint.conflict", path(conflict.Path))
	case errors.As(err, &image):
		return provider.Fail(call, client.CodeInvalidImage, "pngquant.error.image", "pngquant.hint.image", path(image.Path))
	case errors.As(err, &animated):
		return provider.Fail(call, client.CodeAnimated, "pngquant.error.animated", "pngquant.hint.animated", path(animated.Path))
	case errors.As(err, &quality):
		return provider.Fail(call, client.CodeQualityTooLow, "pngquant.error.quality", "pngquant.hint.quality", path(quality.Path))
	case errors.As(err, &size):
		return provider.Fail(call, client.CodeNotSmaller, "pngquant.error.size", "pngquant.hint.size", path(size.Path))
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "pngquant.error."+invalid.Part, "pngquant.hint."+invalid.Part, path(invalid.Path))
	}
	return provider.Fail(call, contract.Runtime, "pngquant.error.runtime", "pngquant.hint.runtime", nil)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

func compress(ctx context.Context, call provider.Call) contract.Outcome {
	api := client.Client{Manifest: manifest}
	on := func(name string) bool { return call.Flags[name] == "true" }
	req := client.Request{
		Input: at(call.Args, 0), Output: at(call.Args, 1), Colors: call.Flags["colors"],
		MinQuality: call.Flags["min-quality"], MaxQuality: call.Flags["max-quality"],
		Speed: call.Flags["speed"], Dither: call.Flags["dither"], Posterize: call.Flags["posterize"],
		Strip: on("strip"), OnlyIfSmaller: on("only-if-smaller"), DryRun: on("dry-run"), Force: on("force"),
	}
	res, err := api.Compress(ctx, call, req)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = api.Compress(ctx, call, req)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"input": res.Input, "output": res.Output, "input_bytes": res.InputBytes, "width": res.Width, "height": res.Height,
		"colors": res.Colors, "metadata_chunks": res.Metadata, "metadata_dropped": res.MetadataDropped,
	}
	names := fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Colors": res.Colors,
		"Before": call.Printer.Size(res.InputBytes), "After": call.Printer.Size(res.Bytes),
	}
	if req.DryRun {
		data["dry_run"], data["expected_bytes"] = true, res.Bytes
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		provider.PrintLine(call, call.Printer.T("pngquant.text.plan", names))
		return contract.Outcome{Data: data}
	}
	data["bytes_written"] = res.Bytes
	if res.Quality != nil {
		data["quality"] = *res.Quality
	}
	provider.PrintLine(call, call.Printer.T("pngquant.text.done", names))
	return contract.Outcome{Data: data}
}
