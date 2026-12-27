// Package khard reads local address books and publishes individual contacts.
package khard

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/khard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r, problem := client.Run(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	if r.Output == "" {
		text := strings.Map(func(ch rune) rune {
			if ch < 32 && ch != '\n' && ch != '\t' {
				return -1
			}
			return ch
		}, r.Text)
		if text != "" {
			provider.PrintLine(c, c.Printer.T("khard.report", map[string]any{"Text": strings.TrimSuffix(text, "\n")}))
		}
		return contract.Outcome{Data: map[string]any{"found": r.Text != "", "bytes": len(r.Text), "text": r.Text}}
	}
	data := map[string]any{"output": r.Output, "overwrite": r.Overwrite}
	key := "khard.saved"
	if c.Flags["dry-run"] == "true" {
		key = "khard.plan"
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(c.Printer, r.Overwrite)
		if c.Path == "khard move" || c.Path == "khard remove" {
			data["pending_checks"] = []provider.PendingCheck{{ID: "publication.rename-noreplace", Message: c.Printer.T("khard.pending")}}
		}
	} else {
		data["bytes"] = r.Bytes
	}
	provider.PrintLine(c, c.Printer.T(key, map[string]any{"Path": provider.Display(r.Output)}))
	return contract.Outcome{Data: data}
}
