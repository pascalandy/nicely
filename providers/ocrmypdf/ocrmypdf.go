// Package ocrmypdf adds searchable text to local documents.
package ocrmypdf

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/ocrmypdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"ocrmypdf process": process}}

func process(ctx context.Context, call provider.Call) contract.Outcome {
	approved := map[string]bool{}
	r, err := client.Process(ctx, call, manifest, approved)
	for errors.Is(err, fs.ErrExist) && call.Flags["dry-run"] != "true" && r.Occupied != "" && !approved[r.Occupied] {
		ok, denied := provider.ConfirmOverwrite(ctx, call, r.Occupied)
		if !ok {
			return denied
		}
		approved[r.Occupied] = true
		r, err = client.Process(ctx, call, manifest, approved)
	}
	if r.Problem != nil {
		return *r.Problem
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(r.Occupied)})
	case errors.Is(err, client.ErrInvalid):
		return provider.Fail(call, contract.UsageInvalid, "ocrmypdf.invalid", "ocrmypdf.fix", nil)
	case errors.Is(err, client.ErrConflict):
		return provider.Fail(call, contract.Runtime, "ocrmypdf.conflict", "ocrmypdf.inspect", nil)
	case err != nil:
		return provider.Fail(call, contract.Runtime, "ocrmypdf.failed", "ocrmypdf.inspect", nil)
	}
	data := map[string]any{"output": call.Args[1], "text_bytes": r.TextBytes}
	key := "ocrmypdf.done"
	if call.Flags["dry-run"] == "true" {
		key = "ocrmypdf.plan"
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(call.Printer, r.Occupied != "")
	} else {
		data["bytes_written"] = r.Bytes
		data["pdfa_part"] = r.ArchivePart
		data["metadata_fields"] = r.MetadataFields
		data["smaller"] = r.Smaller
	}
	provider.PrintLine(call, call.Printer.T(key, map[string]any{"Output": provider.Display(call.Args[1])}))
	return contract.Outcome{Data: data, Warnings: r.Warnings}
}
