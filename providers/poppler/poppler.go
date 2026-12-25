// Package poppler provides local commands that extract the text of PDF files with pdftotext.
package poppler

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/poppler/client"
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

// Provider registers the poppler commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"poppler text": write, "poppler layout": write, "poppler raw": write, "poppler html": write,
	"poppler words": write, "poppler blocks": write, "poppler table": write, "poppler encodings": encodings,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bad *client.DocumentError
	var locked *client.PasswordError
	var empty *client.NoTextError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "poppler.error.conflict", "poppler.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bad):
		return provider.Fail(call, client.CodeInputInvalid, "poppler.error.document", "poppler.hint.document", fields{"Path": provider.Display(bad.Path)})
	case errors.As(err, &locked):
		return provider.Fail(call, client.CodePasswordRequired, "poppler.error.password", "poppler.hint.password", fields{"Path": provider.Display(locked.Path)})
	case errors.As(err, &empty):
		return provider.Fail(call, client.CodeNoText, "poppler.error.no_text", "poppler.hint.no_text", fields{"Path": provider.Display(empty.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "poppler.error.invalid", "poppler.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "poppler.error.runtime", "poppler.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	f := call.Flags
	return client.Request{
		Verb: strings.TrimPrefix(call.Path, "poppler "), Input: call.Args[0], Output: call.Args[1],
		DryRun: f["dry-run"] == "true", Force: f["force"] == "true",
		Options: client.Options{
			First: f["first-page"], Last: f["last-page"], Crop: f["crop"], Encoding: f["encoding"],
			Hyphens: f["hyphens"], Spacing: f["column-spacing"],
			NoDiagonal: f["no-diagonal"] == "true", NoPageBreaks: f["no-page-breaks"] == "true", URLs: f["urls"] == "true",
		},
	}
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), client.Client{Manifest: manifest}
	res, err := api.Write(ctx, call, r)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !r.DryRun && !r.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Write(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{"output": r.Output, "pages": res.Pages, "words": res.Words, "characters": res.Characters, "document_warnings": res.Warnings}
	switch r.Verb {
	case "text", "layout", "raw":
		data["lines"], data["unencoded"] = res.Lines, res.Unencoded
	case "html":
		data["lines"] = res.Lines
	case "blocks", "table":
		data["lines"], data["blocks"] = res.Lines, res.Blocks
	}
	text := "poppler.text.done"
	if r.DryRun {
		text = "poppler.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(r.Output), "Pages": res.Pages, "Words": res.Words, "Size": call.Printer.Size(res.Bytes)}))
	if res.Warnings > 0 {
		provider.PrintLine(call, call.Printer.T("poppler.text.warnings", fields{"Warnings": res.Warnings}))
	}
	if res.Unencoded > 0 {
		provider.PrintLine(call, call.Printer.T("poppler.text.unencoded", fields{"Characters": res.Unencoded}))
	}
	return contract.Outcome{Data: data}
}

func encodings(ctx context.Context, call provider.Call) contract.Outcome {
	names, err := client.Client{Manifest: manifest}.Encodings(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	for _, name := range names {
		provider.PrintLine(call, call.Printer.T("poppler.text.encoding", fields{"Name": i18n.Clip(name)}))
	}
	return contract.Outcome{Data: fields{"count": len(names), "encodings": names}}
}
