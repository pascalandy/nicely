// Package espeakng exposes local speech synthesis and language tools.
package espeakng

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/providers/espeakng/client"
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

// Provider registers the eSpeak NG commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"espeakng voices": handle, "espeakng phonemes": handle, "espeakng ipa": handle, "espeakng trace": handle,
	"espeakng render": handle, "espeakng split": handle, "espeakng save": handle, "espeakng dictionary": handle,
	"espeakng debug": handle, "espeakng intonations": handle, "espeakng tables": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r := client.Request{Verb: strings.TrimPrefix(c.Path, "espeakng "), Voice: c.Flags["voice"], Dry: c.Flags["dry-run"] == "true", Force: c.Flags["force"] == "true"}
	args := c.Args
	if r.Verb != "voices" && len(args) > 0 {
		if r.Verb != "dictionary" && r.Verb != "debug" && r.Verb != "intonations" && r.Verb != "tables" {
			r.Text = args[0]
			args = args[1:]
		}
		if len(args) > 0 {
			r.Output = args[0]
		}
	}
	result, err := client.Run(ctx, c, manifest, r)
	if errors.Is(err, fs.ErrExist) && !r.Force {
		if r.Dry {
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(r.Output)})
		}
		if ok, out := provider.ConfirmOverwrite(ctx, c, r.Output); !ok {
			return out
		}
		r.Force = true
		result, err = client.Run(ctx, c, manifest, r)
	}
	if result.Problem != nil {
		return *result.Problem
	}
	if errors.Is(err, client.ErrInput) {
		return provider.Fail(c, contract.UsageInvalid, "espeakng.invalid", "espeakng.fix", nil)
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return provider.Fail(c, contract.Runtime, "espeakng.changed", "espeakng.inspect", nil)
	}
	if err != nil {
		return provider.Fail(c, contract.Runtime, "espeakng.runtime", "espeakng.retry", nil)
	}
	data := fields{"bytes": result.Size, "output": r.Output}
	msg := "espeakng.done"
	if r.Output == "" {
		msg = "espeakng.result"
		data = fields{"bytes": result.Size, "text": result.Text}
	} else if r.Dry {
		msg = "espeakng.plan"
		data = fields{"output": r.Output, "dry_run": true, "overwrite": result.Exists, "pending_checks": provider.PendingWrite(c.Printer, result.Exists)}
	}
	provider.PrintLine(c, c.Printer.T(msg, fields{"Path": provider.Display(r.Output), "Text": strings.TrimSuffix(result.Text, "\n"), "Bytes": result.Size}))
	return contract.Outcome{Data: data}
}
