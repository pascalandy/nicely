// Package pdftk provides local PDF commands.
package pdftk

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/pdftk/client"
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

// Provider registers the pdftk commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"pdftk rewrite": document(rewrite), "pdftk cat": document(assemble), "pdftk shuffle": document(assemble),
	"pdftk rotate": document(rotate), "pdftk background": document(overlay), "pdftk stamp": document(overlay),
	"pdftk encrypt": document(encrypt), "pdftk decrypt": document(decrypt), "pdftk fill-form": document(fillForm),
	"pdftk update-info": document(updateInfo), "pdftk attach": document(attach),
	"pdftk export-info": document(exportInfo), "pdftk generate-fdf": document(generateFDF),
	"pdftk burst": burst, "pdftk unpack": unpack,
	"pdftk info": info, "pdftk fields": formFields, "pdftk annotations": annotations,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var done *client.OutcomeError
	var occupied *client.OverwriteError
	var own *client.CodeError
	var bad *client.UsageError
	switch {
	case errors.As(err, &done):
		return done.Outcome
	case errors.As(err, &occupied):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(occupied.Path)})
	case errors.As(err, &own):
		return provider.Fail(call, own.Code, "pdftk.error."+string(own.Code), "pdftk.hint."+string(own.Code), fields{"Path": provider.Display(own.Detail)})
	case errors.As(err, &bad):
		return provider.Fail(call, contract.UsageInvalid, "pdftk.error.usage", "pdftk.hint."+bad.Hint, fields{"Detail": i18n.Clip(bad.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "pdftk.error.runtime", "pdftk.hint.runtime", nil)
}

func on(call provider.Call, name string) bool { return call.Flags[name] == "true" }

// reply is what a command that writes one file tells the caller.
type reply struct {
	saved client.Saved
	pages int
	data  fields
}

func ofDocument(d client.Document, data fields) reply {
	data["restricted_input"] = d.Restricted
	return reply{d.Saved, d.Pages, data}
}

// step runs one command, and returns the path of its output with the answer.
type step func(c *client.Client, call provider.Call, t client.Target) (reply, error)

// outputs gives the position of the output argument. Every other command has it in second place.
var outputs = map[string]int{
	"pdftk cat": 0, "pdftk shuffle": 0, "pdftk background": 2, "pdftk stamp": 2, "pdftk fill-form": 2, "pdftk update-info": 2,
}

// document wraps a step with the program check, the confirmation, and the answer.
func document(run step) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		c, err := client.New(ctx, call, manifest)
		if err != nil {
			return failure(call, err)
		}
		at, found := outputs[call.Path]
		if !found {
			at = 1
		}
		t := client.Target{Path: call.Args[at], DryRun: on(call, "dry-run"), Force: on(call, "force")}
		out, err := run(c, call, t)
		var occupied *client.OverwriteError
		if errors.As(err, &occupied) && !t.DryRun {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
			if !confirmed {
				return denied
			}
			t.Force = true
			out, err = run(c, call, t)
		}
		if err != nil {
			return failure(call, err)
		}
		return answer(call, t, out)
	}
}

func answer(call provider.Call, t client.Target, out reply) contract.Outcome {
	data := out.data
	data["output"], data["pages"] = t.Path, out.pages
	text := "pdftk.text.done"
	if t.DryRun {
		text = "pdftk.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, out.saved.Replaces, provider.PendingWrite(call.Printer, out.saved.Replaces)
	} else {
		data["bytes_written"] = out.saved.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(t.Path), "Pages": out.pages}))
	notice(call, data["restricted_input"] == true)
	if changed, counted := data["changed_fields"]; counted {
		provider.PrintLine(call, call.Printer.T("pdftk.text.changed", fields{"Total": changed}))
	}
	return contract.Outcome{Data: data}
}

func notice(call provider.Call, restricted bool) {
	if restricted {
		provider.PrintLine(call, call.Printer.T("pdftk.text.restricted", nil))
	}
}
