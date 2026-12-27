// Package units exposes GNU Units conversions and definition checks.
package units

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/units/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the offline commands.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"units convert": run, "units reduce": run, "units compatible": run, "units list": run,
		"units file": run, "units check": run, "units trace": run,
	},
}

func run(ctx context.Context, call provider.Call) contract.Outcome {
	r, stop := client.Read(ctx, call, manifest)
	if stop != nil {
		return *stop
	}
	data := map[string]any{"text": r.Text, "count": r.Count}
	message := "units.result"
	switch call.Path {
	case "units convert":
		data["value"] = r.Values[0]
		data["values"] = r.Values
		data["target"] = call.Args[1]
		data["reciprocal"] = r.Reciprocal
		if r.Reciprocal {
			message = "units.inverse"
		}
	case "units file":
		data = map[string]any{"path": r.Text, "absolute": true}
	case "units check":
		data = map[string]any{"valid": true, "count": r.Count}
		message = "units.valid"
	case "units compatible":
		if r.Count == 0 {
			message = "units.empty"
		}
	}
	if !call.JSON {
		provider.PrintLine(call, call.Printer.T(message, map[string]any{"Text": r.Text, "Count": r.Count}))
	}
	return contract.Outcome{Data: data}
}
