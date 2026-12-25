// Package zbar reads barcodes and QR codes from local images through Nicely.
package zbar

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/zbar/client"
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

// Provider registers the zbar commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"zbar scan":    handleScan,
		"zbar extract": handleExtract,
	},
}

type fields = map[string]any

var pathMessages = map[contract.Code]string{
	client.CodeFileNotFound:      "file_not_found",
	client.CodePermissionDenied:  "permission_denied",
	client.CodeUnsupportedFormat: "unsupported_format",
	client.CodeInvalidImage:      "invalid_image",
	client.CodeNoCode:            "no_code",
	client.CodeOutputConflict:    "output_conflict",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var path *client.PathError
	if errors.As(err, &path) {
		if name, ok := pathMessages[path.Code]; ok {
			return provider.Fail(call, path.Code, "zbar.error."+name, "zbar.hint."+name, fields{"Path": provider.Display(path.Path)})
		}
	}
	var multiple *client.MultipleCodesError
	if errors.As(err, &multiple) {
		return provider.Fail(call, client.CodeMultipleCodes, "zbar.error.multiple_codes", "zbar.hint.multiple_codes",
			fields{"Path": provider.Display(multiple.Path), "Codes": multiple.Count})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "zbar.error.usage", "zbar.hint."+usage.Field,
			fields{"Detail": i18n.Clip(usage.Detail), "Symbologies": strings.Join(client.Symbologies, ", ")})
	}
	return provider.Fail(call, contract.Runtime, "zbar.error.runtime", "zbar.hint.runtime", nil)
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func request(call provider.Call) client.Request {
	return client.Request{
		Input:       argAt(call.Args, 0),
		Symbologies: call.Lists["symbology"],
		Inverted:    call.Flags["inverted"] == "true",
		First:       call.Flags["first"] == "true",
	}
}

func handleScan(ctx context.Context, call provider.Call) contract.Outcome {
	req := request(call)
	codes, err := client.Client{Manifest: manifest}.Scan(ctx, call, req)
	if err != nil {
		return mapError(call, err)
	}
	if len(codes) == 0 {
		provider.PrintLine(call, call.Printer.T("zbar.text.none", fields{"Input": provider.Display(req.Input)}))
	}
	items := make([]fields, 0, len(codes))
	for _, code := range codes {
		text, ok := code.Text()
		encoding := "text"
		shown := provider.Display(text)
		if !ok {
			text, encoding = base64.StdEncoding.EncodeToString(code.Payload), "base64"
			shown = call.Printer.T("zbar.text.binary", fields{"Size": call.Printer.Size(int64(len(code.Payload)))})
		}
		item := fields{
			"symbology": code.Symbology, "page": code.Page, "data": text, "encoding": encoding,
			"charset_guessed": code.Guessed, "orientation": code.Orientation,
		}
		if code.Bounds != nil {
			item["bounds"] = fields{"x": code.Bounds.X, "y": code.Bounds.Y, "width": code.Bounds.Width, "height": code.Bounds.Height}
		}
		items = append(items, item)
		line := "zbar.text.code"
		if code.Guessed {
			line = "zbar.text.code_guessed"
		}
		provider.PrintLine(call, call.Printer.T(line, fields{"Symbology": code.Symbology, "Page": code.Page, "Data": shown}))
	}
	return contract.Outcome{Data: fields{
		"input": req.Input, "count": len(items), "codes": items, "inverted": req.Inverted, "first": req.First,
	}}
}

func handleExtract(ctx context.Context, call provider.Call) contract.Outcome {
	req := client.ExtractRequest{
		Request: request(call),
		Output:  argAt(call.Args, 1),
		Force:   call.Flags["force"] == "true",
		DryRun:  call.Flags["dry-run"] == "true",
	}
	c := client.Client{Manifest: manifest}
	result, err := c.Extract(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		result, err = c.Extract(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	data := fields{
		"input": req.Input, "output": req.Output, "symbology": result.Code.Symbology, "page": result.Code.Page,
		"inverted": req.Inverted, "first": req.First,
	}
	line := "zbar.text.extracted"
	if req.DryRun {
		line = "zbar.text.extract_planned"
		data["dry_run"], data["overwrite"], data["payload_bytes"] = true, result.Overwrite, result.PayloadBytes
		data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
	} else {
		data["bytes_written"] = result.PayloadBytes
	}
	provider.PrintLine(call, call.Printer.T(line, fields{
		"Input": provider.Display(req.Input), "Output": provider.Display(req.Output), "Size": call.Printer.Size(result.PayloadBytes),
	}))
	return contract.Outcome{Data: data}
}
