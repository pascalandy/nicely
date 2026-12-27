// Package numbat provides scientific calculations and script execution.
package numbat

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/numbat/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"numbat evaluate": handle, "numbat run": handle, "numbat defaults": handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	result, problem := client.Execute(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	data := map[string]any{"output": result.Text}
	if result.Digits > 0 {
		data["significant_digits"] = result.Digits
	} else {
		lines := 0
		if result.Text != "" {
			lines = 1 + strings.Count(result.Text, "\n")
		}
		data["lines"] = lines
		if result.Number != nil {
			data["number"] = *result.Number
		}
	}
	if result.Text != "" {
		provider.PrintLine(call, result.Text)
	}
	return contract.Outcome{Data: data}
}
