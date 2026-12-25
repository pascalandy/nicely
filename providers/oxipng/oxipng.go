// Package oxipng provides local PNG optimization commands.
package oxipng

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/oxipng/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the oxipng commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"oxipng optimize": optimize, "oxipng replace": batch, "oxipng export": batch, "oxipng estimate": estimate,
}}

type fields = map[string]any

func fail(call provider.Call, code contract.Code, key string, data fields) contract.Outcome {
	return provider.Fail(call, code, "oxipng.error."+key, "oxipng.hint."+key, data)
}

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var path *client.PathError
	var damage *client.DamageError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &path):
		data := fields{"Path": provider.Display(path.Path)}
		if path.Code == contract.ConfirmationRequired {
			return provider.Fail(call, path.Code, "confirm.required", "confirm.hint", data)
		}
		return fail(call, path.Code, strings.ToLower(strings.TrimPrefix(string(path.Code), "OXIPNG_")), data)
	case errors.As(err, &damage):
		return fail(call, contract.Runtime, "damage", fields{"Path": provider.Display(damage.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "oxipng.error.invalid", "oxipng.hint."+invalid.Hint, fields{"Detail": i18n.Clip(provider.Display(invalid.Detail))})
	}
	return fail(call, contract.Runtime, "runtime", nil)
}

func request(ctx context.Context, call provider.Call) (client.Request, error) {
	options, err := client.ParseOptions(call.Flags)
	r := client.Request{
		Options: options, Inputs: call.Args, Output: call.Flags["output-dir"], Suffix: call.Flags["suffix"],
		Recursive: call.Flags["recursive"] == "true", DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	switch call.Path {
	case "oxipng optimize":
		r.Inputs, r.Output = call.Args[:1], call.Args[1]
	case "oxipng replace":
		r.Place = client.InPlace
	case "oxipng export":
		r.Place = client.ToFolder
	}
	if call.Mode == contract.Interactive {
		r.Confirm = func(path string) error {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return &client.WrapError{Outcome: denied}
			}
			return nil
		}
	}
	return r, err
}

func write(ctx context.Context, call provider.Call) ([]client.File, client.Request, error) {
	r, err := request(ctx, call)
	if err != nil {
		return nil, r, err
	}
	files, err := client.Client{Manifest: manifest}.Write(ctx, call, r)
	return files, r, err
}

func describe(f client.File) fields {
	return fields{
		"input": f.Input, "output": f.Output, "changed": f.Changed,
		"bytes_before": f.Before, "bytes_after": f.After, "bytes_saved": f.Before - f.After,
		"width": f.Width, "height": f.Height, "bit_depth": f.Depth, "interlaced": f.Interlaced,
		"animated": f.Animated, "frames": f.Frames, "lossless": f.Lossless,
		"metadata": names(f.Metadata), "metadata_count": len(f.Metadata), "removed": names(f.Removed), "trailing_removed": f.Trailing,
	}
}

// names gives an empty list instead of null.
func names(list []string) []string { return append([]string{}, list...) }

func say(call provider.Call, key string, f client.File) {
	provider.PrintLine(call, call.Printer.T("oxipng.text."+key, fields{
		"Input": provider.Display(f.Input), "Output": provider.Display(f.Output),
		"Before": call.Printer.Size(f.Before), "After": call.Printer.Size(f.After),
	}))
}

// plan adds the keys of a dry run.
func plan(call provider.Call, data fields, files []client.File) {
	replaced := 0
	for _, f := range files {
		if f.Replaces {
			replaced++
		}
	}
	pending := provider.PendingWrite(call.Printer, replaced > 0)
	if replaced > 0 && replaced < len(files) {
		pending = append(pending, provider.PendingWrite(call.Printer, false)...)
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, replaced > 0, pending
}

func optimize(ctx context.Context, call provider.Call) contract.Outcome {
	files, r, err := write(ctx, call)
	if err == nil {
		err = files[0].Err
	}
	if err != nil {
		return failure(call, err)
	}
	data, text := describe(files[0]), "done"
	if r.DryRun {
		text = "plan"
		plan(call, data, files)
	}
	say(call, text, files[0])
	return contract.Outcome{Data: data}
}

func batch(ctx context.Context, call provider.Call) contract.Outcome {
	files, r, err := write(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	out := contract.Outcome{}
	var before, after int64
	changed, interlaced, metadata, failed, lossless := 0, 0, 0, 0, true
	for _, f := range files {
		if f.Err != nil {
			failed++
			say(call, "failed", f)
			out.Results = append(out.Results, contract.Item{Data: fields{"input": f.Input, "output": f.Output}, Errors: failure(call, f.Err).Errors})
			continue
		}
		before, after, metadata, lossless = before+f.Before, after+f.After, metadata+len(f.Metadata), lossless && f.Lossless
		if f.Changed {
			changed++
		}
		if f.Interlaced {
			interlaced++
		}
		text := "done"
		switch {
		case r.Place == client.InPlace && !f.Changed:
			text = "same"
		case r.DryRun:
			text = "plan"
		}
		say(call, text, f)
		out.Results = append(out.Results, contract.Item{Data: describe(f)})
	}
	data := fields{
		"files": len(files) - failed, "changed_files": changed, "bytes_before": before, "bytes_after": after, "bytes_saved": before - after,
		"interlaced_files": interlaced, "lossless": lossless, "metadata_count": metadata,
	}
	if r.DryRun {
		plan(call, data, files)
	}
	out.Data = data
	if failed > 0 {
		out.Errors = fail(call, contract.Runtime, "batch", nil).Errors
	}
	return out
}

func estimate(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := request(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	list, err := client.Client{Manifest: manifest}.Estimate(ctx, call, r)
	if err != nil {
		return failure(call, err)
	}
	out := contract.Outcome{}
	var before, after int64
	for _, e := range list {
		before, after = before+e.Before, after+e.After
		say(call, "estimate", client.File{Input: e.Input, Before: e.Before, After: e.After})
		out.Results = append(out.Results, contract.Item{Data: fields{
			"input": e.Input, "bytes_before": e.Before, "bytes_after": e.After, "bytes_saved": e.Before - e.After,
		}})
	}
	out.Data = fields{"files": len(list), "bytes_before": before, "bytes_after": after, "bytes_saved": before - after}
	return out
}
