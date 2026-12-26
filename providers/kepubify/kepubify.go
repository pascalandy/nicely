// Package kepubify provides the command that converts an EPUB book to a Kobo EPUB book.
package kepubify

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/kepubify/client"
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

// Provider registers the kepubify commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"kepubify convert": convert,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var book *client.BookError
	var encrypted *client.EncryptedError
	var kepub *client.KepubError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "kepubify.error.conflict", "kepubify.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &book):
		return provider.Fail(call, client.CodeInputInvalid, "kepubify.error.book", "kepubify.hint.book."+book.Cause, fields{"Path": provider.Display(book.Path)})
	case errors.As(err, &encrypted):
		return provider.Fail(call, client.CodeInputEncrypted, "kepubify.error.encrypted", "kepubify.hint.encrypted", fields{"Path": provider.Display(encrypted.Path)})
	case errors.As(err, &kepub):
		return provider.Fail(call, client.CodeInputKepub, "kepubify.error.kepub", "kepubify.hint.kepub", fields{"Path": provider.Display(kepub.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "kepubify.error.invalid", "kepubify.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "kepubify.error.runtime", "kepubify.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	on := func(name string) bool { return call.Flags[name] == "true" }
	r := client.Request{
		Hyphenation: call.Flags["hyphenation"], CSS: call.Lists["css"], Replace: call.Lists["replace"],
		Smarten: on("smarten-punctuation"), Reprocess: on("reprocess-kepub"), DryRun: on("dry-run"), Force: on("force"),
	}
	if len(call.Args) > 1 {
		r.Input, r.Output = call.Args[0], call.Args[1]
	}
	return r
}

func convert(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), client.Client{Manifest: manifest}
	res, err := api.Convert(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !r.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Convert(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"output": r.Output, "documents": res.Documents, "kobo_spans": res.Spans, "typographic_marks": res.Marks,
		"css_documents": res.CSSDocuments, "hyphenation_on": res.HyphenationOn, "hyphenation_off": res.HyphenationOff,
		"replacements": res.Replacements, "reprocessed": res.Reprocessed, "title_page_added": res.TitlePage, "missing_documents": res.Missing,
	}
	text := "kepubify.text.done"
	if r.DryRun {
		text = "kepubify.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Documents": res.Documents, "Spans": res.Spans, "Replacements": res.Replacements,
	}))
	if res.Missing > 0 {
		provider.PrintLine(call, call.Printer.T("kepubify.text.missing", fields{"Total": res.Missing}))
	}
	return contract.Outcome{Data: data}
}
