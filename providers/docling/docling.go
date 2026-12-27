// Package docling exposes local conversions and offline Docling metadata.
package docling

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/providers/docling/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"docling convert": handle, "docling models": handle, "docling options": handle}}

type fields = map[string]any

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	req, ok := call.Requirement("docling")
	if !ok {
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			return failure(ctx, call, err)
		}
		req = m.Requirements["docling"]
	}
	c, err := client.Open(ctx, req)
	if err != nil {
		return failure(ctx, call, err)
	}
	switch call.Path {
	case "docling models":
		rows, err := c.Models(ctx)
		if err != nil {
			return failure(ctx, call, err)
		}
		names := make([]string, len(rows))
		for i, row := range rows {
			names[i] = provider.Display(row["name"].(string))
		}
		provider.PrintLine(call, call.Printer.T("docling.presets", fields{"Names": strings.Join(names, ", ")}))
		return contract.Outcome{Data: fields{"models": rows, "count": len(rows)}}
	case "docling options":
		s, err := c.Options(ctx, call.Args)
		if err != nil {
			return failure(ctx, call, err)
		}
		provider.PrintLine(call, call.Printer.T("docling.table", fields{"Table": s}))
		return contract.Outcome{Data: fields{"options": s, "details": len(call.Args) == 2}}
	default:
		if len(call.Args) != 2 {
			return failure(ctx, call, client.ErrUsage)
		}
		j := client.Conversion{Input: call.Args[0], Output: call.Args[1], Format: call.Flags["to"], Fetch: call.Flags["html-image-fetch"], Chunks: call.Flags["chunks-type"], OCR: call.Flags["ocr"] == "true", Tables: call.Flags["tables"] == "true", Artifacts: call.Flags["artifacts-path"], Cache: call.Flags["model-cache"], Pipeline: call.Flags["pipeline"], Classify: call.Flags["enrich-picture-classes"] == "true"}
		if j.Format == "" {
			j.Format = "md"
		}
		dry := call.Flags["dry-run"] == "true"
		size, err := j.Convert(ctx, c, dry)
		if err != nil {
			return failure(ctx, call, err)
		}
		data := fields{"output": j.Output, "format": j.Format}
		key := "docling.saved"
		if dry {
			key = "docling.plan"
			data["dry_run"] = true
			data["pending_checks"] = provider.PendingWrite(call.Printer, false)
		} else {
			data["bytes_written"] = size
		}
		provider.PrintLine(call, call.Printer.T(key, fields{"Path": provider.Display(j.Output)}))
		if j.OCR {
			warning := call.Printer.T("docling.ocr-warning", nil)
			data["ocr_warning"] = warning
			provider.PrintLine(call, warning)
		}
		return contract.Outcome{Data: data}
	}
}

func failure(ctx context.Context, call provider.Call, err error) contract.Outcome {
	if ctx.Err() != nil {
		return contract.Outcome{Signal: client.StopSignal(ctx)}
	}
	code, key := contract.Runtime, "runtime"
	switch {
	case errors.Is(err, client.ErrCache):
		code, key = contract.PrereqMissing, "cache"
	case errors.Is(err, client.ErrMissing):
		code, key = contract.PrereqMissing, "missing"
	case errors.Is(err, client.ErrInput):
		code, key = "DOCLING_INVALID_INPUT", "invalid"
	case errors.Is(err, fs.ErrExist):
		code, key = "DOCLING_OUTPUT_EXISTS", "exists"
	case errors.Is(err, client.ErrUsage):
		code, key = contract.UsageInvalid, "usage"
	}
	return provider.Fail(call, code, "docling.error."+key, "docling.hint."+key, nil)
}
