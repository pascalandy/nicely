// Package rmlint reports local file lint without modifying the scanned files.
package rmlint

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/providers/rmlint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"rmlint duplicate-directories": handle, "rmlint empty-directories": handle, "rmlint script": handle,
	"rmlint equal": handle, "rmlint hash": handle,
	"rmlint duplicates": handle, "rmlint compare": handle, "rmlint empty": handle,
	"rmlint protect": handle, "rmlint csv": handle, "rmlint replay": handle,
}}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r := client.Request{Mode: strings.TrimPrefix(c.Path, "rmlint "), Input: c.Args[0], Output: c.Args[len(c.Args)-1], Force: c.Flags["force"] == "true", Dry: c.Flags["dry-run"] == "true", Manifest: manifest}
	if len(c.Args) == 3 {
		r.Other = c.Args[1]
	}
	var result client.Result
	var err error
	if r.Mode == "hash" || r.Mode == "equal" {
		result, err = r.Read(ctx, c)
	} else {
		result, err = r.Run(ctx, c)
	}
	if errors.Is(err, fs.ErrExist) && result.Overwrite && !r.Dry && !r.Force {
		ok, denied := provider.ConfirmOverwrite(ctx, c, r.Output)
		if !ok {
			return denied
		}
		r.Force = true
		result, err = r.Run(ctx, c)
	}
	if result.Problem != nil {
		return *result.Problem
	}
	switch {
	case errors.Is(err, client.ErrInput):
		return provider.Fail(c, contract.UsageInvalid, "rmlint.input", "rmlint.input_hint", nil)
	case errors.Is(err, client.ErrOutput):
		return provider.Fail(c, contract.UsageInvalid, "rmlint.output", "rmlint.output_hint", nil)
	case errors.Is(err, fs.ErrExist):
		return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(r.Output)})
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(c, contract.Runtime, "rmlint.changed", "rmlint.output_hint", nil)
	case err != nil:
		return provider.Fail(c, contract.Runtime, "rmlint.failed", "rmlint.retry", nil)
	}
	if r.Mode == "hash" {
		provider.PrintLine(c, c.Printer.T("rmlint.digest", map[string]any{"Digest": result.Digest}))
		return contract.Outcome{Data: map[string]any{"digest": result.Digest, "digest_bits": len(result.Digest) * 4}}
	}
	if r.Mode == "equal" {
		key := "rmlint.different"
		if result.Equal {
			key = "rmlint.same"
		}
		provider.PrintLine(c, c.Printer.T(key, nil))
		return contract.Outcome{Data: map[string]any{"equal": result.Equal}}
	}
	data := map[string]any{"output": r.Output}
	text := map[string]any{"Output": provider.Display(r.Output)}
	if r.Dry {
		data["dry_run"] = true
		data["overwrite"] = result.Overwrite
		data["pending_checks"] = append(provider.PendingWrite(c.Printer, result.Overwrite), provider.PendingCheck{ID: "report.verify", Message: c.Printer.T("rmlint.pending", nil)})
		provider.PrintLine(c, c.Printer.T("rmlint.plan", text))
	} else {
		data["bytes_written"] = result.Bytes
		data["findings"] = result.Findings
		data["originals"] = result.Originals
		data["paranoid"] = result.Paranoid
		data["protected_originals"] = result.Protected
		data["unreadable"] = result.Unreadable.Count
		provider.PrintLine(c, c.Printer.N("rmlint.saved", result.Findings, text))
		if lost := result.Unreadable; lost.Count > 0 {
			data["first_unreadable"] = lost.First
			provider.PrintLine(c, c.Printer.N("rmlint.unreadable", lost.Count, map[string]any{"Path": provider.Display(lost.First)}))
		}
	}
	return contract.Outcome{Data: data}
}
