// Package m4btool prepares local audiobooks.
package m4btool

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/m4btool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider exposes m4b-tool operations.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"m4btool merge":           handle,
	"m4btool merge-tags":      handle,
	"m4btool merge-filenames": handle,
	"m4btool split":           handle,
	"m4btool split-fixed":     handle,
	"m4btool chapters":        handle,
	"m4btool meta":            handle,
	"m4btool export-chapters": handle,
	"m4btool export-cover":    handle,
	"m4btool import-chapters": handle,
	"m4btool tag":             handle,
	"m4btool remove":          handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, problem := client.Run(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	if r.Dry {
		pending := provider.PendingWrite(c.Printer, false)
		if r.Folder {
			pending = []provider.PendingCheck{{ID: "publication.rename", Message: c.Printer.T("m4btool.folder")}}
		}
		provider.PrintLine(c, c.Printer.T("m4btool.plan", map[string]any{"Path": provider.Display(r.Text)}))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": r.Text, "pending_checks": pending}}
	}
	provider.PrintLine(c, c.Printer.T("m4btool.done", map[string]any{"Text": provider.Display(r.Text)}))
	data := map[string]any{"count": r.Count, "text": r.Text}
	if r.Metadata != nil {
		data["second_chapter_ms"] = r.SecondMS
		for _, key := range []string{"title", "artist", "cover"} {
			data["has_"+key] = r.Metadata[key] != ""
		}
	}
	for k, v := range r.Metadata {
		data[k] = v
	}
	return contract.Outcome{Data: data}
}
