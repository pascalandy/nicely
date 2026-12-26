// Package opustools provides local commands that make, decode, and check Opus audio files.
package opustools

import (
	"context"
	"embed"
	"errors"
	"math"

	"github.com/pascalandy/nicely/providers/opustools/client"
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

// Provider registers the opustools commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"opustools encode": encode, "opustools decode": decode, "opustools info": info,
}}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteError
	var file *client.FileError
	var usage *client.UsageError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &file):
		message := map[contract.Code]string{
			client.CodeInputInvalid: "input", client.CodeFormatUnsupported: "format",
			client.CodePictureInvalid: "picture", client.CodeOutputConflict: "conflict",
		}[file.Code]
		return provider.Fail(call, file.Code, "opustools.error."+message, "opustools.hint.file."+file.Hint, fields{"Path": provider.Display(file.Path)})
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "opustools.error.usage", "opustools.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "opustools.error.runtime", "opustools.hint.runtime", nil)
}

// target reads the outputs of the call.
func target(call provider.Call, output string) client.Target {
	f := call.Flags
	return client.Target{Output: output, Range: f["save-range"], DryRun: f["dry-run"] == "true", Force: f["force"] == "true"}
}

// confirm asks about each occupied path in turn, and repeats the call after a yes. A dry run never asks.
func confirm(ctx context.Context, call provider.Call, t *client.Target, try func() error) *contract.Outcome {
	for {
		err := try()
		var occupied *client.OverwriteError
		if errors.As(err, &occupied) && !t.DryRun && len(t.Confirmed) < 2 {
			if yes, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path); !yes {
				return &denied
			}
			t.Confirmed = append(t.Confirmed, occupied.Path)
			continue
		}
		if err != nil {
			out := failure(call, err)
			return &out
		}
		return nil
	}
}

// answer adds what both writing commands say of their files. replaces and replacesRange were read before the call.
func answer(call provider.Call, t client.Target, data fields, size int64, replaces, replacesRange bool) contract.Outcome {
	data["output"] = t.Output
	if t.Range != "" {
		data["range_output"] = t.Range
	}
	if !t.DryRun {
		data["bytes_written"] = size
		return contract.Outcome{Data: data}
	}
	pending := provider.PendingWrite(call.Printer, replaces)
	if t.Range != "" && replacesRange != replaces {
		pending = append(pending, provider.PendingWrite(call.Printer, replacesRange)...)
	}
	data["dry_run"], data["overwrite"], data["pending_checks"], data["bytes_planned"] = true, replaces || replacesRange, pending, size
	return contract.Outcome{Data: data}
}

func round(value float64, places int) float64 {
	scale := math.Pow10(places)
	return math.Round(value*scale) / scale
}

// messages gives an empty list, not null, and bounds each text.
func messages(list []string) []string {
	clipped := []string{}
	for _, text := range list {
		clipped = append(clipped, i18n.Clip(text))
	}
	return clipped
}

func printMessages(call provider.Call, list []string) {
	for _, text := range list {
		provider.PrintLine(call, i18n.Clip(text))
	}
}

func encodeRequest(call provider.Call) client.EncodeRequest {
	f := call.Flags
	on := func(name string) bool { return f[name] == "true" }
	r := client.EncodeRequest{EncodeOptions: client.EncodeOptions{
		Raw: on("raw"), RawBigEndian: on("raw-big-endian"), RawBits: f["raw-bits"], RawRate: f["raw-rate"], RawChannels: f["raw-channels"],
		IgnoreLength: on("ignore-length"), Bitrate: f["bitrate"], RateMode: f["rate-mode"], Signal: f["signal"], Complexity: f["complexity"],
		FrameSize: f["frame-size"], ExpectLoss: f["expect-loss"], Downmix: f["downmix"], MaxDelay: f["max-delay"],
		NoPhaseInversion: on("no-phase-inversion"), Pictures: call.Lists["picture"], Padding: f["padding"], Serial: f["serial"],
		DiscardComments: on("discard-comments"), DiscardPictures: on("discard-pictures"),
	}}
	if len(call.Args) == 2 {
		r.Input, r.Target = call.Args[0], target(call, call.Args[1])
	}
	for _, name := range []string{"title", "artist", "album", "track-number", "genre", "date"} {
		tag := name
		if name == "track-number" {
			tag = "tracknumber"
		}
		values := call.Lists[name]
		if value, set := f[name]; set {
			values = []string{value}
		}
		for _, value := range values {
			r.Tags = append(r.Tags, tag+"="+value)
		}
	}
	r.Tags = append(r.Tags, call.Lists["comment"]...)
	return r
}

func encode(ctx context.Context, call provider.Call) contract.Outcome {
	r := encodeRequest(call)
	replaces, replacesRange := r.Replaces(r.Output), r.Replaces(r.Range)
	var res client.Encoded
	if failed := confirm(ctx, call, &r.Target, func() (err error) { res, err = tool.Encode(ctx, call, r); return err }); failed != nil {
		return *failed
	}
	seconds := float64(res.Length) / 48000
	bitrate := round(float64(res.Bytes)*8/1000/seconds, 2)
	data := fields{
		"input_format": res.Source.Format, "input_channels": res.Source.Channels, "input_sample_rate": res.Source.Rate, "length_checked": res.Source.Frames >= 0,
		"channels": res.Channels, "seconds": round(seconds, 3), "audio_kbps": bitrate, "gain_db": round(float64(res.Gain)/256, 2),
		"packets": res.Packets, "speech_packets": res.Speech, "packet_ms": float64(res.PacketTime) / 48,
		"smallest_packet": res.SmallestPacket, "largest_packet": res.LargestPacket, "pages": res.Pages,
		"comments": len(res.Comments), "pictures": res.Pictures(), "padding": res.Padding, "serial": res.Serial, "messages": messages(res.Messages),
	}
	text := "opustools.text.encoded"
	if r.DryRun {
		text = "opustools.text.encode_plan"
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Size": call.Printer.Size(res.Size), "Seconds": round(seconds, 1), "Channels": res.Channels, "Bitrate": round(bitrate, 0),
	}))
	if res.Channels < res.Source.Channels {
		provider.PrintLine(call, call.Printer.T("opustools.text.downmixed", fields{"From": res.Source.Channels, "To": res.Channels}))
	}
	if res.Source.Frames < 0 {
		provider.PrintLine(call, call.Printer.T("opustools.text.unchecked", nil))
	}
	printMessages(call, res.Messages)
	return answer(call, r.Target, data, res.Size, replaces, replacesRange)
}

func decode(ctx context.Context, call provider.Call) contract.Outcome {
	f := call.Flags
	r := client.DecodeRequest{
		Format: f["format"], Rate: f["rate"], Gain: f["gain"], PacketLoss: f["packet-loss"],
		Stereo: f["stereo"] == "true", NoDither: f["no-dither"] == "true", Floats: f["float"] == "true",
	}
	if r.Format == "" {
		r.Format = "wav"
	}
	if len(call.Args) == 2 {
		r.Input, r.Target = call.Args[0], target(call, call.Args[1])
	}
	replaces, replacesRange := r.Replaces(r.Output), r.Replaces(r.Range)
	var res client.Decoded
	if failed := confirm(ctx, call, &r.Target, func() (err error) { res, err = tool.Decode(ctx, call, r); return err }); failed != nil {
		return *failed
	}
	seconds := float64(res.Frames) / float64(res.Rate)
	data := fields{
		"format": r.Format, "sample_rate": res.Rate, "channels": res.Channels, "bits": res.Bits, "frames": res.Frames, "seconds": round(seconds, 3),
		"streams": res.Links, "peak": round(res.Peak, 6), "silent": res.Peak == 0, "messages": messages(res.Messages),
	}
	text := "opustools.text.decoded"
	if r.DryRun {
		text = "opustools.text.decode_plan"
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Size": call.Printer.Size(res.Size), "Seconds": round(seconds, 1), "Channels": res.Channels, "Rate": res.Rate,
	}))
	printMessages(call, res.Messages)
	return answer(call, r.Target, data, res.Size, replaces, replacesRange)
}
