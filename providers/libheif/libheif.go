// Package libheif provides local commands that decode HEIC, HEIF, and AVIF files.
package libheif

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/libheif/client"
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

// Provider registers the libheif commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"libheif convert": write, "libheif frames": write, "libheif tiles": write, "libheif auxiliary": write,
	"libheif exif": write, "libheif xmp": write, "libheif item": write, "libheif decoders": decoders,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bad *client.ImageError
	var part *client.PartError
	var decoder *client.DecoderError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "libheif.error.conflict", "libheif.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bad):
		return provider.Fail(call, client.CodeInputInvalid, "libheif.error.image", "libheif.hint.image."+bad.Cause, fields{"Path": provider.Display(bad.Path)})
	case errors.As(err, &part):
		return provider.Fail(call, client.CodePartMissing, "libheif.error.part."+part.Verb, "libheif.hint.part."+part.Verb, fields{"Path": provider.Display(part.Path)})
	case errors.As(err, &decoder):
		return provider.Fail(call, client.CodeDecoderMissing, "libheif.error.decoder", "libheif.hint.decoder", fields{"Path": provider.Display(decoder.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "libheif.error.invalid", "libheif.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "libheif.error.runtime", "libheif.hint.runtime", nil)
}

func request(ctx context.Context, call provider.Call) client.Request {
	f := call.Flags
	r := client.Request{
		Verb: strings.TrimPrefix(call.Path, "libheif "), Input: call.Args[0], Output: call.Args[len(call.Args)-1],
		DryRun: f["dry-run"] == "true", Force: f["force"] == "true",
		Options: client.Options{Quality: f["quality"], Decoder: f["decoder"], Upsampling: f["chroma-upsampling"], Compression: f["png-compression-level"], Background: f["background"]},
	}
	if r.Verb == "item" {
		r.Type = call.Args[1]
	}
	r.Confirm = func(path string) error {
		if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
			return &client.WrapError{Outcome: denied}
		}
		return nil
	}
	return r
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(ctx, call)
	res, err := client.Client{Manifest: manifest}.Write(ctx, call, r)
	if err != nil {
		return failure(call, err)
	}
	picture := res.Format != "exif" && res.Format != "xmp" && res.Format != "item"
	outputs := make([]fields, len(res.Files))
	text := "libheif.text.done"
	if r.DryRun {
		text = "libheif.text.plan"
	}
	for i, f := range res.Files {
		outputs[i] = fields{"path": f.Path, "bytes": f.Bytes}
		line := fields{"Output": provider.Display(f.Path), "Size": call.Printer.Size(f.Bytes)}
		if picture {
			outputs[i]["width"], outputs[i]["height"], outputs[i]["bit_depth"], outputs[i]["alpha"] = f.Width, f.Height, f.Depth, f.Alpha
			line["Width"], line["Height"] = f.Width, f.Height
			provider.PrintLine(call, call.Printer.T(text+".image", line))
			continue
		}
		provider.PrintLine(call, call.Printer.T(text, line))
	}
	data := fields{"files": len(res.Files), "outputs": outputs}
	if picture {
		first := res.Files[0]
		data["format"], data["width"], data["height"], data["bit_depth"], data["alpha"] = res.Format, first.Width, first.Height, first.Depth, first.Alpha
		data["lost_metadata"], data["decoding_warnings"] = res.Metadata, res.Warnings
		if res.Metadata+res.Warnings > 0 {
			provider.PrintLine(call, call.Printer.T("libheif.text.losses", fields{"Metadata": res.Metadata, "Warnings": res.Warnings}))
		}
	}
	if r.DryRun {
		replaced := res.Replaced()
		pending := provider.PendingWrite(call.Printer, replaced > 0)
		if replaced > 0 && replaced < len(res.Files) {
			pending = append(pending, provider.PendingWrite(call.Printer, false)...)
		}
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, replaced > 0, pending
	} else {
		data["bytes_written"] = res.Bytes()
	}
	return contract.Outcome{Data: data}
}

func decoders(ctx context.Context, call provider.Call) contract.Outcome {
	list, formats, err := client.Client{Manifest: manifest}.Decoders(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	rows := make([]fields, len(list))
	for i, d := range list {
		rows[i] = fields{"format": d.Format, "id": d.ID, "name": d.Name}
		provider.PrintLine(call, call.Printer.T("libheif.text.decoder", fields{"Format": i18n.Clip(d.Format), "ID": i18n.Clip(d.ID), "Name": i18n.Clip(d.Name)}))
	}
	if len(list) == 0 {
		provider.PrintLine(call, call.Printer.T("libheif.text.no_decoder", nil))
	}
	return contract.Outcome{Data: fields{"formats": formats, "count": len(list), "decoders": rows}}
}
