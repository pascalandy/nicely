// Package pandoc exposes local document conversion and reference information.
package pandoc

import (
	"context"
	"embed"
	"hash/crc32"
	"strings"

	"github.com/pascalandy/nicely/providers/pandoc/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the Pandoc commands.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"pandoc convert": read, "pandoc inputs": read, "pandoc outputs": read,
		"pandoc extensions": read, "pandoc styles": read, "pandoc languages": read,
		"pandoc template": read, "pandoc data": read, "pandoc style": read,
		"pandoc arguments": read, "pandoc media": read, "pandoc lua": read,
		"pandoc export": write, "pandoc pdf": write, "pandoc extract": write, "pandoc reference": write,
	},
}

func read(ctx context.Context, call provider.Call) contract.Outcome {
	result, problem := client.Read(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(call, call.Printer.T("pandoc.answer", map[string]any{"Text": strings.TrimSuffix(result.Text, "\n")}))
	return contract.Outcome{Data: map[string]any{"text": result.Text, "bytes": result.Bytes, "crc32": int64(crc32.ChecksumIEEE([]byte(result.Text)))}}
}
