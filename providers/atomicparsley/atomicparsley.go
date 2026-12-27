// Package atomicparsley exposes MPEG-4 metadata operations.
package atomicparsley

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/platform"

	"github.com/pascalandy/nicely/providers/atomicparsley/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider binds the commands to the same preparation and publication checks.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for _, path := range client.Paths() {
		h[path] = handle
	}
	return h
}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	dry := c.Flags["dry-run"] == "true"
	r, err := client.Run(ctx, c, manifest, c.Flags["force"] == "true")
	if errors.Is(err, fs.ErrExist) && !dry {
		ok, problem := provider.ConfirmOverwrite(ctx, c, c.Args[1])
		if !ok {
			return problem
		}
		r, err = client.Run(ctx, c, manifest, true)
	}
	if r.Problem != nil {
		return *r.Problem
	}
	if errors.Is(err, fs.ErrExist) {
		return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(c.Args[1])})
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return provider.Fail(c, "ATOMICPARSLEY_OUTPUT_CONFLICT", "atomicparsley.conflict", "atomicparsley.fix", nil)
	}
	var invalid *client.Invalid
	if errors.As(err, &invalid) {
		key := "atomicparsley." + invalid.Reason
		hint := key + "-hint"
		if invalid.Reason == "flag" {
			hint = "atomicparsley.flag-" + invalid.Flag
			switch c.Path + " " + invalid.Flag {
			case "atomicparsley set-id3 rating":
				hint = "atomicparsley.flag-set-id3-rating"
			case "atomicparsley set-3gp year":
				hint = "atomicparsley.flag-set-3gp-year"
			case "atomicparsley set-3gp keyword":
				hint = "atomicparsley.flag-set-3gp-keyword"
			}
		}
		return provider.Fail(c, contract.UsageInvalid, key, hint, map[string]any{"Value": provider.Display(invalid.Value), "Flag": invalid.Flag})
	}
	if errors.Is(err, client.ErrInvalid) {
		return provider.Fail(c, contract.UsageInvalid, "atomicparsley.invalid", "atomicparsley.fix", nil)
	}
	if err != nil {
		return provider.Fail(c, contract.Runtime, "atomicparsley.runtime", "atomicparsley.retry", nil)
	}
	if len(r.Messages) > 0 || len(c.Args) > 1 {
		r.Data["messages"] = r.Messages
	}
	if r.Report != "" {
		provider.PrintLine(c, c.Printer.T("atomicparsley.report", map[string]any{"Path": provider.Display(c.Path)}))
		provider.PrintLine(c, r.Report)
		return contract.Outcome{Data: r.Data}
	}
	data := r.Data
	data["output"] = c.Args[1]
	msg := "atomicparsley.done"
	if dry {
		msg = "atomicparsley.plan"
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(c.Printer, r.Overwrite)
	} else {
		data["bytes_written"] = r.Bytes
	}
	provider.PrintLine(c, c.Printer.T(msg, map[string]any{"Path": provider.Display(c.Args[1])}))
	return contract.Outcome{Data: data}
}
