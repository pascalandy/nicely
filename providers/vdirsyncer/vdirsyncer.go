// Package vdirsyncer exposes local calendar and contact synchronization.
package vdirsyncer

import (
	"context"
	"embed"
	"errors"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/providers/vdirsyncer/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"vdirsyncer showconfig": handle,
	"vdirsyncer discover":   handle,
	"vdirsyncer sync":       handle,
	"vdirsyncer metasync":   handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	verb := strings.TrimPrefix(call.Path, "vdirsyncer ")
	wantArgs := 2
	if verb == "showconfig" {
		wantArgs = 1
	}
	if len(call.Args) != wantArgs {
		return provider.Fail(call, contract.UsageInvalid, "vdirsyncer.usage.invalid", "vdirsyncer.usage.hint", nil)
	}
	output := ""
	if wantArgs == 2 {
		output = call.Args[1]
	}
	p, err := (client.Client{Manifest: manifest}).Run(ctx, call, verb, call.Args[0], output)
	if err != nil {
		var failure *client.Failure
		switch {
		case errors.As(err, &failure):
			return failure.Outcome
		case errors.Is(err, client.ErrUID):
			return provider.Fail(call, "VDIRSYNCER_INVALID_PAIR", "vdirsyncer.uid.invalid", "vdirsyncer.uid.hint", nil)
		case errors.Is(err, client.ErrInput):
			return provider.Fail(call, "VDIRSYNCER_INVALID_PAIR", "vdirsyncer.pair.invalid", "vdirsyncer.pair.hint", nil)
		case errors.Is(err, client.ErrOutput):
			return provider.Fail(call, "VDIRSYNCER_OUTPUT_UNAVAILABLE", "vdirsyncer.output.invalid", "vdirsyncer.output.hint", nil)
		case errors.Is(err, client.ErrConflict):
			return provider.Fail(call, "VDIRSYNCER_CONFLICT", "vdirsyncer.conflict.detected", "vdirsyncer.conflict.hint", nil)
		default:
			return provider.Fail(call, contract.Runtime, "vdirsyncer.run.failed", "vdirsyncer.run.hint", nil)
		}
	}
	data := map[string]any{"extension": p.Extension, "left_items": p.Left, "right_items": p.Right}
	vars := map[string]any{"Left": provider.Display(filepath.Join(p.Root, "left")), "Right": provider.Display(filepath.Join(p.Root, "right")), "Extension": p.Extension, "Output": provider.Display(output)}
	key := "vdirsyncer.done." + verb
	if verb == "showconfig" {
		data["left"] = filepath.Join(p.Root, "left")
		data["right"] = filepath.Join(p.Root, "right")
		data["storages"] = 2
	} else {
		data["output"] = output
		if call.Flags["dry-run"] == "true" {
			key = "vdirsyncer.plan." + verb
			data["dry_run"] = true
			data["pending_checks"] = []provider.PendingCheck{{ID: "vdirsyncer.execute", Message: call.Printer.T("vdirsyncer.plan.pending")}, {ID: "publication.rename", Message: call.Printer.T("vdirsyncer.plan.publish")}}
		} else {
			data["collections"] = 1
		}
	}
	provider.PrintLine(call, call.Printer.T(key, vars))
	return contract.Outcome{Data: data}
}
