// Package markitdown provides the conversion of local files to Markdown through Nicely.
package markitdown

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/markitdown/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the markitdown commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"markitdown convert": handle,
		"markitdown pipe":    handle,
	},
}

type fields = map[string]any

func mapError(call provider.Call, input string, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "markitdown.error.usage", "markitdown.hint."+usage.HintKey, fields{"Value": provider.Display(usage.Value)})
	}
	var subject *client.SubjectError
	if errors.As(err, &subject) {
		key := "missing_extra"
		if subject.Code != client.CodeMissingExtra {
			key = strings.ToLower(strings.TrimPrefix(string(subject.Code), "MARKITDOWN_"))
		}
		out := provider.Fail(call, subject.Code, "markitdown.error."+key, "markitdown.hint."+key, fields{"Path": provider.Display(subject.Subject)})
		if subject.Code == client.CodeMissingExtra {
			out.Errors[0].Next = []string{"uv", "tool", "install", "--force", "markitdown[all]"}
		}
		return out
	}
	return provider.Fail(call, contract.Runtime, "markitdown.error.runtime", "markitdown.hint.runtime", fields{"Path": provider.Display(input)})
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	req := client.Request{
		Input: call.Args[0], Output: call.Args[1],
		Pipe:         call.Path == "markitdown pipe",
		Hints:        client.Hints{Extension: call.Flags["extension"], MIMEType: call.Flags["mime-type"], Charset: call.Flags["charset"]},
		KeepDataURIs: call.Flags["keep-data-uris"] == "true",
		Force:        call.Flags["force"] == "true",
		DryRun:       call.Flags["dry-run"] == "true",
	}
	c := client.Client{Manifest: manifest}
	res, err := c.Convert(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !req.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Convert(ctx, call, req)
	}
	if err != nil {
		return mapError(call, req.Input, err)
	}
	return report(call, req, res)
}

func report(call provider.Call, req client.Request, res client.Result) contract.Outcome {
	data := fields{"input": req.Input, "output": req.Output, "format": string(res.Format), "keep_data_uris": req.KeepDataURIs}
	words := fields{"Input": provider.Display(req.Input), "Output": provider.Display(req.Output), "Format": string(res.Format), "Size": call.Printer.Size(res.Bytes)}
	if req.DryRun {
		provider.PrintLine(call, call.Printer.T("markitdown.text.dry_run", words))
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(call.Printer, res.Overwrite)
	} else {
		provider.PrintLine(call, call.Printer.T("markitdown.text.done", words))
		data["bytes_written"] = res.Bytes
	}
	data["lines"] = res.Lines
	out := contract.Outcome{Data: data}
	warn := func(code contract.Code, key, message string) {
		out.Warnings = append(out.Warnings, contract.Problem{Code: code, Message: message, Hint: call.Printer.T("markitdown.hint." + key)})
	}
	path := fields{"Path": words["Input"]}
	if res.Rounded > 0 {
		data["rounded_numbers"] = res.Rounded
		warn(client.WarnRoundedNumbers, "rounded", call.Printer.N("markitdown.warning.rounded", res.Rounded, path))
	}
	if res.Format == client.FormatZIP {
		data["converted_files"], data["skipped_files"], data["skipped"] = res.Files, len(res.Skipped), res.Skipped
		if len(res.Skipped) > 0 {
			names := make([]string, len(res.Skipped))
			for i, name := range res.Skipped {
				names[i] = provider.Display(name)
			}
			provider.PrintLine(call, call.Printer.T("markitdown.text.skipped", fields{"Names": strings.Join(names, ", ")}))
			warn(client.WarnSkippedFiles, "skipped", call.Printer.N("markitdown.warning.skipped", len(res.Skipped), path))
		}
	}
	if res.PlainText {
		warn(client.WarnPlainText, "plain", call.Printer.T("markitdown.warning.plain", path))
	}
	return out
}
