// Package things exposes read-only Things views.
package things

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/thingscli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for _, v := range strings.Fields("inbox today upcoming anytime completed someday canceled trash todos all areas projects logbook logtoday createdtoday tags deadlines search") {
		h["thingscli "+v] = read
	}
	return h
}

func read(ctx context.Context, c provider.Call) contract.Outcome {
	result, problem := client.Read(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(c, c.Printer.N("thingscli.text", result.Count, map[string]any{"Format": result.Format}))
	provider.PrintLine(c, provider.Display(result.Content))
	data := map[string]any{"format": result.Format, "count": result.Count, "bytes": len(result.Content)}
	if result.Format == "json" {
		data["items"] = result.Items
	} else {
		data["content"] = result.Content
	}
	return contract.Outcome{Data: data}
}
