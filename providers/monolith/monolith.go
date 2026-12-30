// Package monolith saves a local web page and its local assets as one HTML file.
package monolith

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/monolith/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the monolith commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"monolith save": save,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var page *client.PageError
	var unreadable *client.UnreadableError
	var missing *client.MissingError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "monolith.error.conflict", "monolith.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &page):
		return provider.Fail(call, client.CodeInputInvalid, "monolith.error.page", "monolith.hint.page."+page.Cause, fields{"Path": provider.Display(page.Path)})
	case errors.As(err, &unreadable):
		return provider.Fail(call, client.CodeAssetUnreadable, "monolith.error.unreadable", "monolith.hint.unreadable", fields{"Path": provider.Display(unreadable.Path)})
	case errors.As(err, &missing):
		return provider.Fail(call, client.CodeAssetMissing, "monolith.error.missing", "monolith.hint.missing", fields{"Total": missing.Count, "First": provider.Display(missing.First)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "monolith.error.invalid", "monolith.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "monolith.error.runtime", "monolith.hint.runtime", nil)
}

func save(ctx context.Context, call provider.Call) contract.Outcome {
	on := func(name string) bool { return call.Flags[name] == "true" }
	baseDir, hasBaseDir := call.Flags["base-dir"]
	r := client.Request{Input: call.Args[0], Output: call.Args[1], DryRun: on("dry-run"), Force: on("force"), Options: client.Options{
		BaseDir: baseDir, HasBaseDir: hasBaseDir, UnwrapNoscript: on("unwrap-noscript"),
		NoAudio: on("no-audio"), NoCSS: on("no-css"), NoFrames: on("no-frames"), NoFonts: on("no-fonts"), NoImages: on("no-images"),
		NoJS: on("no-js"), NoVideo: on("no-video"), Isolate: on("isolate"), AllowMissing: on("allow-missing"),
	}}
	api := client.Client{Manifest: manifest}
	res, err := api.Save(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !r.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Save(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"output": r.Output, "isolated": r.Isolate, "embedded_files": res.Files, "outside_files": res.Outside,
		"images": res.Images, "styles": res.Styles, "scripts": res.Scripts, "fonts": res.Fonts,
		"frames": res.Frames, "audio": res.Audio, "videos": res.Videos,
		"missing_assets": res.Missing + res.Left, "remote_assets": res.Remote, "local_links": res.LocalLinks,
		"replaced_characters": res.Replaced, "unwrapped_noscripts": res.UnwrappedNoscripts,
	}
	text := "monolith.text.done"
	if r.DryRun {
		text = "monolith.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(r.Output), "Files": res.Files}))
	if res.Missing+res.Left+res.Remote+res.LocalLinks+res.Replaced+res.Outside > 0 {
		provider.PrintLine(call, call.Printer.T("monolith.text.limits", fields{
			"Missing": res.Missing + res.Left, "Remote": res.Remote, "Links": res.LocalLinks, "Replaced": res.Replaced, "Outside": res.Outside,
		}))
	}
	return contract.Outcome{Data: data}
}
