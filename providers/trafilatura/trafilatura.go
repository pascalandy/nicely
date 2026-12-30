// Package trafilatura extracts articles from saved HTML.
package trafilatura

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/trafilatura/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"trafilatura extract": extract}}

func extract(ctx context.Context, call provider.Call) contract.Outcome {
	result, failure := client.Extract(ctx, call, manifest)
	if failure != nil {
		return *failure
	}
	provider.PrintLine(call, strings.TrimSuffix(result.Content, "\n"))
	data := map[string]any{"content": result.Content, "format": result.Format, "bytes": len(result.Content)}
	if result.Text != "" {
		data["text"] = result.Text
	}
	if result.Metadata != nil {
		data["metadata"] = result.Metadata
	}
	return contract.Outcome{Data: data}
}
