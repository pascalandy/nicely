// Package libreoffice converts and reads local office files.
package libreoffice

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/libreoffice/client"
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
	"libreoffice convert": handle, "libreoffice text": handle, "libreoffice scripts": handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	if len(c.Args) == 0 || c.Path == "libreoffice convert" && (len(c.Args) != 2 || c.Args[1] == "") {
		return provider.Fail(c, contract.UsageInvalid, "libreoffice.usage", "libreoffice.hint", nil)
	}
	r := client.Request{Input: c.Args[0], Scripts: c.Path == "libreoffice scripts", Preview: c.Flags["dry-run"] == "true"}
	if c.Path == "libreoffice convert" {
		r.Output = c.Args[1]
	}
	result, bad := client.Run(ctx, c, manifest, r)
	if bad != nil {
		return *bad
	}
	data := map[string]any{"input": r.Input}
	key := "done"
	if r.Output == "" {
		key = "content"
		data["text"] = result.Text
		data["bytes_read"] = len(result.Text)
	} else {
		data["output"] = r.Output
		if r.Preview {
			key = "preview"
			data["dry_run"] = true
			data["pending_checks"] = provider.PendingWrite(c.Printer, false)
		} else {
			data["bytes_written"] = result.Bytes
		}
	}
	provider.PrintLine(c, c.Printer.T("libreoffice."+key, map[string]any{"Path": provider.Display(r.Output), "Text": result.Text}))
	return contract.Outcome{Data: data}
}
