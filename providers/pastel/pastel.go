// Package pastel converts and manipulates colors with Pastel.
package pastel

import (
	"context"
	"embed"
	"hash/crc32"

	"github.com/pascalandy/nicely/providers/pastel/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the read-only color commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"pastel color":      run("color"),
	"pastel colorblind": run("colorblind"),
	"pastel colorcheck": run("colorcheck"),
	"pastel complement": run("complement"),
	"pastel darken":     run("darken"),
	"pastel desaturate": run("desaturate"),
	"pastel distinct":   run("distinct"),
	"pastel format":     run("format"),
	"pastel gradient":   run("gradient"),
	"pastel gray":       run("gray"),
	"pastel lighten":    run("lighten"),
	"pastel list":       run("list"),
	"pastel mix":        run("mix"),
	"pastel paint":      run("paint"),
	"pastel random":     run("random"),
	"pastel rotate":     run("rotate"),
	"pastel saturate":   run("saturate"),
	"pastel set":        run("set"),
	"pastel sort-by":    run("sort-by"),
	"pastel textcolor":  run("textcolor"),
	"pastel to-gray":    run("to-gray"),
}}

func run(op string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		result, problem := client.Run(ctx, call, manifest, op)
		if problem != nil {
			return *problem
		}
		provider.PrintLine(call, result.Output)
		return contract.Outcome{Data: map[string]any{"output": result.Output, "lines": result.Lines, "crc32": crc32.ChecksumIEEE([]byte(result.Output))}}
	}
}
