// Package songsee provides one command that draws local audio.
package songsee

import (
	"context"
	"embed"
	"errors"
	"math"

	"github.com/pascalandy/nicely/providers/songsee/client"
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

// Provider registers the songsee commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"songsee draw": draw}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var audio *client.AudioError
	var format *client.FormatError
	var usage *client.UsageError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "songsee.error.conflict", "songsee.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &audio):
		return provider.Fail(call, client.CodeInputInvalid, "songsee.error.audio", "songsee.hint.audio."+audio.Cause, fields{"Path": provider.Display(audio.Path)})
	case errors.As(err, &format):
		return provider.Fail(call, client.CodeFormatUnsupported, "songsee.error.unsupported", "songsee.hint.unsupported", fields{"Path": provider.Display(format.Path)})
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "songsee.error.usage", "songsee.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "songsee.error.runtime", "songsee.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	f := call.Flags
	r := client.Request{DryRun: f["dry-run"] == "true", Force: f["force"] == "true", Options: client.Options{
		Views: call.Lists["view"], Style: f["style"], Width: f["width"], Height: f["height"], Window: f["window"], Hop: f["hop"],
		Start: f["start"], Duration: f["duration"], MinFreq: f["min-freq"], MaxFreq: f["max-freq"],
	}}
	if len(call.Args) == 2 {
		r.Input, r.Output = call.Args[0], call.Args[1]
	}
	return r
}

func draw(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), client.Client{Manifest: manifest}
	res, err := api.Draw(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !r.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Draw(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	seconds := func(samples int) float64 { return math.Round(1000*float64(samples)/float64(res.SampleRate)) / 1000 }
	data := fields{
		"output": r.Output, "format": res.Format, "width": res.Width, "height": res.Height,
		"views": res.Views, "columns": res.Columns, "rows": res.Rows, "style": res.Style,
		"sample_rate": res.SampleRate, "audio_seconds": seconds(res.Length), "drawn_seconds": seconds(res.Samples),
		"brightness": math.Round(100*res.Brightness) / 100, "blank": res.Blank,
	}
	text := "songsee.text.done"
	if r.DryRun {
		text = "songsee.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Width": res.Width, "Height": res.Height, "Views": len(res.Views), "Seconds": seconds(res.Samples),
	}))
	return contract.Outcome{Data: data}
}
