// Package sox provides local audio commands.
package sox

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/sox/client"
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

// Provider registers the sox commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"sox convert": write, "sox combine": write, "sox effect": write, "sox split": write, "sox generate": write, "sox record": write,
	"sox noise profile": write, "sox noise reduce": write, "sox spectrogram": write, "sox spectrum": write, "sox plot": write,
	"sox inspect": inspect, "sox stats": stats, "sox play": play, "sox list": list,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bad *client.AudioError
	var effect *client.EffectError
	var mismatch *client.MismatchError
	var empty *client.NoAudioError
	var device *client.DeviceError
	var invalid *client.InvalidError
	fail := func(code contract.Code, id string, data fields) contract.Outcome {
		return provider.Fail(call, code, "sox.error."+id, "sox.hint."+id, data)
	}
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return fail(client.CodeOutputConflict, "conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bad):
		return fail(client.CodeAudioInvalid, "audio", fields{"Path": provider.Display(bad.Path), "Detail": i18n.Clip(bad.Detail)})
	case errors.As(err, &effect):
		return fail(client.CodeEffectInvalid, "effect", fields{"Detail": i18n.Clip(effect.Detail)})
	case errors.As(err, &mismatch):
		return fail(client.CodeInputMismatch, "mismatch", fields{"Path": provider.Display(mismatch.Path), "Detail": mismatch.Detail})
	case errors.As(err, &empty):
		return fail(client.CodeNoAudio, "empty", nil)
	case errors.As(err, &device):
		return fail(client.CodeDeviceUnavailable, "device", fields{"Name": provider.Display(device.Name), "Detail": i18n.Clip(device.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "sox.error.invalid", "sox.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "sox.error.runtime", "sox.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func request(ctx context.Context, call provider.Call) client.Request {
	r := client.Request{
		Verb: strings.TrimPrefix(call.Path, "sox "), Inputs: call.Args, Flags: call.Flags, Lists: call.Lists,
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	switch r.Verb {
	case "combine":
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
	case "generate", "record", "plot":
		r.Output, r.Inputs = call.Args[0], nil
	case "convert", "effect", "split", "noise profile", "noise reduce", "spectrogram", "spectrum":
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

func describe(a client.Sound) fields {
	comments := a.Comments
	if comments == nil {
		comments = []string{}
	}
	return fields{
		"format": a.Format, "encoding": a.Encoding, "rate": a.Rate, "channels": a.Channels, "bits": a.Bits, "samples": a.Samples,
		"seconds": a.Seconds(), "peak": a.Peak, "rms": a.RMS, "comments": comments,
	}
}
