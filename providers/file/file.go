// Package file identifies files and verifies SHA-256 checksums.
package file

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/file/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the read-only commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"file identify": read("identify"), "file mime": read("mime"), "file encoding": read("encoding"), "file extensions": read("extensions"), "file inside": read("inside"), "file apple": read("apple"), "file sum": read("sum"), "file check": read("check"),
}}

func read(job string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		path := call.Args[0]
		value, bad := client.Read(ctx, call, manifest, job, path)
		if bad != nil {
			return *bad
		}
		provider.PrintLine(call, call.Printer.T("file.result", map[string]any{"Value": provider.Display(value)}))
		data := map[string]any{"input": path, job: value}
		if job == "check" {
			data["matched"] = 1 + strings.Count(value, "\n")
		} else {
			data["result_bytes"] = len(value)
		}
		return contract.Outcome{Data: data}
	}
}
