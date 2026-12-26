// Package gifsicle provides local commands for GIF images and animations.
package gifsicle

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/gifsicle/client"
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

// Provider registers the gifsicle commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"gifsicle info":  info,
	"gifsicle merge": write, "gifsicle explode": write, "gifsicle select": write, "gifsicle delete": write,
	"gifsicle insert": write, "gifsicle append": write, "gifsicle replace": write,
	"gifsicle resize": write, "gifsicle crop": write, "gifsicle rotate": write, "gifsicle flip": write,
	"gifsicle screen": write, "gifsicle position": write,
	"gifsicle optimize": write, "gifsicle unoptimize": write, "gifsicle colors": write, "gifsicle palette": write,
	"gifsicle recolor": write, "gifsicle colormap": write, "gifsicle transparent": write, "gifsicle background": write, "gifsicle interlace": write,
	"gifsicle delay": write, "gifsicle disposal": write, "gifsicle loop": write,
	"gifsicle comment": write, "gifsicle name": write, "gifsicle app-extension": write, "gifsicle extension": write, "gifsicle strip": write,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var image *client.ImageError
	var frame *client.FrameError
	var color *client.ColorError
	var complicated *client.ComplexError
	var large *client.LargeError
	var invalid *client.InvalidError
	fail := func(code contract.Code, id, path string, more fields) contract.Outcome {
		data := fields{"Path": provider.Display(path)}
		for key, value := range more {
			data[key] = value
		}
		return provider.Fail(call, code, "gifsicle.error."+id, "gifsicle.hint."+id, data)
	}
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return fail(client.CodeOutputConflict, "conflict", conflict.Path, nil)
	case errors.As(err, &image):
		return fail(client.CodeInvalidImage, "image", image.Path, nil)
	case errors.As(err, &frame):
		return fail(client.CodeFrameNotFound, "frame", frame.Path, fields{"Frame": i18n.Clip(frame.Frame), "Count": frame.Count, "Last": frame.Count - 1})
	case errors.As(err, &color):
		return fail(client.CodeColorNotFound, "color", color.Path, fields{"Color": i18n.Clip(color.Color)})
	case errors.As(err, &complicated):
		return fail(client.CodeTooComplex, "complex", complicated.Path, nil)
	case errors.As(err, &large):
		return fail(client.CodeTooLarge, "large", large.Path, nil)
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "gifsicle.error.invalid", "gifsicle.usage."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "gifsicle.error.runtime", "gifsicle.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func request(ctx context.Context, call provider.Call) client.Request {
	r := client.Request{
		Verb: strings.TrimPrefix(call.Path, "gifsicle "), Flags: call.Flags, Lists: call.Lists,
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	if r.Verb == "merge" {
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
	} else {
		r.Inputs, r.Output = call.Args[:1], call.Args[1]
	}
	if call.Mode == contract.Interactive {
		r.Confirm = func(path string) error {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return &client.WrapError{Outcome: denied}
			}
			return nil
		}
	}
	return r
}

// describe leaves out a value that the frames do not share, and one that the GIF does not have.
func describe(f client.Facts) fields {
	data := fields{
		"width": f.Width, "height": f.Height, "frames": f.Frames, "duration_ms": f.DurationMS, "loops": f.Loop >= 0,
		"colors": f.Colors, "transparent": f.Transparent, "interlaced_frames": f.InterlacedFrames, "local_tables": f.LocalTables,
		"comments": f.Comments, "names": f.Names, "extensions": f.Extensions, "left": f.Left, "top": f.Top,
	}
	for key, value := range map[string]int{"loop_count": f.Loop, "background_index": f.Background, "delay_ms": f.Delay, "disposal": f.Disposal} {
		if value >= 0 {
			data[key] = value
		}
	}
	return data
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(ctx, call)
	res, err := client.Client{Manifest: manifest}.Write(ctx, call, r)
	if err != nil {
		return failure(call, err)
	}
	data := describe(res.Facts)
	data["inputs"], data["output"], data["input_bytes"] = append(append([]string{}, r.Inputs...), r.Lists["add"]...), r.Output, res.InputBytes
	data["messages"], data["file_count"] = res.Messages, len(res.Files)
	if res.SameFrames != nil {
		data["same_frames"] = *res.SameFrames
	}
	text, size := "gifsicle.text.done", "bytes_written"
	replaces := false
	if r.DryRun {
		text, size = "gifsicle.text.plan", "expected_bytes"
	}
	files := make([]fields, len(res.Files))
	for i, f := range res.Files {
		files[i] = fields{"path": f.Path, "bytes": f.Bytes, "frame": f.Frame}
		replaces = replaces || f.Replaces
		provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(f.Path), "Size": call.Printer.Size(f.Bytes)}))
	}
	data["files"], data[size] = files, res.Bytes
	provider.PrintLine(call, call.Printer.T("gifsicle.text.facts", facts(res.Facts)))
	for _, line := range res.Messages {
		provider.PrintLine(call, call.Printer.T("gifsicle.text.message", fields{"Text": i18n.Clip(line)}))
	}
	if r.DryRun {
		data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(call.Printer, replaces)
	}
	return contract.Outcome{Data: data}
}

func facts(f client.Facts) fields {
	return fields{"Width": f.Width, "Height": f.Height, "Frames": f.Frames, "Duration": f.DurationMS, "Colors": f.Colors}
}

func info(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := client.Client{Manifest: manifest}.Inspect(ctx, call, call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	list := make([]fields, len(res.List))
	provider.PrintLine(call, provider.Display(call.Args[0]))
	provider.PrintLine(call, call.Printer.T("gifsicle.text.facts", facts(res.Facts)))
	for i, f := range res.List {
		list[i] = fields{
			"index": f.Index, "name": f.Name, "width": f.Width, "height": f.Height, "left": f.Left, "top": f.Top, "delay_ms": f.DelayMS,
			"disposal": f.Disposal, "interlaced": f.Interlaced, "transparent": f.Transparent >= 0, "compressed_bytes": f.CompressedBytes, "local_colors": f.Colors,
		}
		provider.PrintLine(call, call.Printer.T("gifsicle.text.frame", fields{
			"Index": f.Index, "Name": i18n.Clip(f.Name), "Width": f.Width, "Height": f.Height, "Left": f.Left, "Top": f.Top, "Delay": f.DelayMS,
		}))
	}
	data := describe(res.Facts)
	data["input"], data["input_bytes"], data["compressed_bytes"] = call.Args[0], res.Bytes, res.CompressedBytes
	data["table_colors"], data["color_table"] = len(res.Colors), append([]string{}, res.Colors...)
	data["comment_texts"], data["extension_texts"] = append([]string{}, res.Comments...), append([]string{}, res.Extensions...)
	data["frame_list"], data["messages"] = list, res.Messages
	return contract.Outcome{Data: data}
}
