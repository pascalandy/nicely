// Package weasyprint provides the command that prints a local HTML page to a PDF file.
package weasyprint

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/weasyprint/client"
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

// Provider registers the weasyprint commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"weasyprint render": render,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var page *client.PageError
	var remote *client.RemoteError
	var missing *client.MissingError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "weasyprint.error.conflict", "weasyprint.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &page):
		return provider.Fail(call, client.CodeInputInvalid, "weasyprint.error.page", "weasyprint.hint.page."+page.Cause, fields{"Path": provider.Display(page.Path)})
	case errors.As(err, &remote):
		return provider.Fail(call, client.CodeResourceRemote, "weasyprint.error.remote", "weasyprint.hint.remote", fields{"Total": remote.Count})
	case errors.As(err, &missing):
		return provider.Fail(call, client.CodeResourceMissing, "weasyprint.error.missing", "weasyprint.hint.missing", fields{"Total": missing.Count})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "weasyprint.error.invalid", "weasyprint.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "weasyprint.error.runtime", "weasyprint.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	on := func(name string) bool { return call.Flags[name] == "true" }
	r := client.Request{
		Variant: call.Flags["pdf-variant"], Stylesheets: call.Lists["stylesheet"], Attachments: call.Lists["attachment"],
		Forms: on("pdf-forms"), Tags: on("pdf-tags"), AllowMissing: on("allow-missing"), DryRun: on("dry-run"), Force: on("force"),
	}
	if len(call.Args) > 1 {
		r.Input, r.Output = call.Args[0], call.Args[1]
	}
	return r
}

func render(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), client.Client{Manifest: manifest}
	res, err := api.Render(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !r.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Render(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"output": r.Output, "variant": r.Variant, "pages": res.Pages, "attachments": res.Attachments, "form_fields": res.Fields,
		"tagged": res.Tagged, "has_language": res.Language, "missing_resources": res.Missing, "remote_resources": res.Remote,
		"accessibility_errors": res.Accessibility, "other_warnings": res.Warnings,
	}
	text := "weasyprint.text.done"
	if r.DryRun {
		text = "weasyprint.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Pages": res.Pages, "Attachments": res.Attachments, "Fields": res.Fields,
	}))
	if res.Losses != (client.Losses{}) {
		provider.PrintLine(call, call.Printer.T("weasyprint.text.losses", fields{
			"Missing": res.Missing, "Remote": res.Remote, "Accessibility": res.Accessibility, "Warnings": res.Warnings,
		}))
	}
	return contract.Outcome{Data: data}
}
