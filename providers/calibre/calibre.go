// Package calibre converts local books and RSS feeds and lists recipes.
package calibre

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/calibre/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider converts local books and lists built-in recipes.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"calibre epub-to-pdf":  convert("epub", "pdf"),
	"calibre pdf-to-epub":  convert("pdf", "epub"),
	"calibre list-recipes": recipes,
	"calibre feed-to-epub": convert("rss", "epub"),
}}

func convert(from, to string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := client.Request{From: from, To: to, DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true"}
		if len(call.Args) == 2 {
			r.Input, r.Output = call.Args[0], call.Args[1]
		}
		res, err := r.Convert(ctx, call, manifest)
		if errors.Is(err, client.ErrOccupied) {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
			if !confirmed {
				return denied
			}
			r.Force = true
			res, err = r.Convert(ctx, call, manifest)
		}
		switch {
		case res.Problem != nil:
			return *res.Problem
		case errors.Is(err, client.ErrInput):
			if from == "rss" {
				return provider.Fail(call, "CALIBRE_INPUT_INVALID", "calibre.error.feed", "calibre.hint.feed", nil)
			}
			return provider.Fail(call, "CALIBRE_INPUT_INVALID", "calibre.error.invalid", "calibre.hint.invalid", nil)
		case errors.Is(err, client.ErrOutput):
			return provider.Fail(call, "CALIBRE_OUTPUT_CONFLICT", "calibre.error.conflict", "calibre.hint.conflict", nil)
		case err != nil:
			return provider.Fail(call, contract.Runtime, "calibre.error.runtime", "calibre.hint.runtime", nil)
		}
		data := map[string]any{"output": r.Output, "format": to, "verified": true}
		text := "calibre.text.done"
		if r.DryRun {
			text = "calibre.text.plan"
			data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(call.Printer, res.Overwrite)
		} else {
			data["bytes_written"] = res.Bytes
			data["overwrite"] = res.Overwrite
		}
		params := map[string]any{"Output": provider.Display(r.Output)}
		if from == "rss" {
			data["articles"], data["links_neutralized"] = res.Articles, res.LinksNeutralized
			params["Articles"] = call.Printer.N("calibre.text.articles", res.Articles)
			params["Links"] = call.Printer.N("calibre.text.links", res.LinksNeutralized)
			text = "calibre.text.done-feed"
			if r.DryRun {
				text = "calibre.text.plan-feed"
			}
		}
		provider.PrintLine(call, call.Printer.T(text, params))
		return contract.Outcome{Data: data}
	}
}

func recipes(ctx context.Context, call provider.Call) contract.Outcome {
	names, problem, err := client.Recipes(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	if err != nil {
		return provider.Fail(call, contract.Runtime, "calibre.error.recipes", "calibre.hint.runtime", nil)
	}
	for _, name := range names {
		provider.PrintLine(call, provider.Display(name))
	}
	return contract.Outcome{Data: map[string]any{"recipes": names, "count": len(names)}}
}
