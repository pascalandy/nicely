// Package daff exposes local table comparisons and edits.
package daff

import (
	"context"
	"embed"
	"errors"
	"os"
	"strings"

	"github.com/pascalandy/nicely/providers/daff/client"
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
	"daff diff": handle, "daff html": handle, "daff patch": handle, "daff merge": handle, "daff render": handle, "daff trim": handle, "daff copy": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	out := c.Args[len(c.Args)-1]
	dry := c.Flags["dry-run"] == "true"
	r, e := client.Execute(ctx, c, manifest, c.Flags["force"] == "true")
	if errors.Is(e, os.ErrExist) && !dry {
		ok, denied := provider.ConfirmOverwrite(ctx, c, out)
		if !ok {
			return denied
		}
		r, e = client.Execute(ctx, c, manifest, true)
	}
	if r.Problem != nil {
		return *r.Problem
	}
	if e != nil {
		var f client.Failure
		if errors.As(e, &f) {
			key := strings.ToLower(strings.TrimPrefix(string(f), "DAFF_"))
			if r.Cause != "" {
				return provider.Fail(c, contract.Code(f), "daff.cause."+r.Cause, "daff.hint."+key, fields{"Column": provider.Display(r.Column), "Line": r.Line})
			}
			return provider.Fail(c, contract.Code(f), "daff."+key, "daff.hint."+key, nil)
		}
		return provider.Fail(c, contract.Runtime, "daff.runtime", "daff.retry", nil)
	}
	data := fields{"input_format": r.InputFormat, "output_format": r.OutputFormat, "output": out, "rows": r.Rows}
	if c.Path != "daff copy" && c.Path != "daff trim" {
		data["added"], data["removed"], data["changed"] = r.Added, r.Removed, r.Changed
	}
	if c.Path == "daff patch" {
		data["order_verified"] = r.OrderVerified
		if !r.OrderVerified {
			provider.PrintLine(c, c.Printer.T("daff.order", nil))
		}
	}
	if c.Path == "daff merge" {
		data["conflicts"] = r.Conflicts
	}
	if c.Path == "daff diff" || c.Path == "daff html" {
		data["different"], data["round_trip"] = r.Different, r.RoundTrip
		data["comparison"] = r.Comparison
		provider.PrintLine(c, c.Printer.T("daff.comparison", fields{"Mode": r.Comparison, "Different": r.Different}))
		if !r.RoundTrip {
			provider.PrintLine(c, c.Printer.T("daff.loss", nil))
		}
	}
	key := "daff.done"
	if dry {
		key = "daff.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, r.Overwrite, provider.PendingWrite(c.Printer, r.Overwrite)
	} else {
		data["bytes_written"] = r.Bytes
	}
	provider.PrintLine(c, c.Printer.T(key, fields{"InputFormat": r.InputFormat, "OutputFormat": r.OutputFormat, "Output": provider.Display(out), "Added": r.Added, "Removed": r.Removed, "Changed": r.Changed, "Conflicts": r.Conflicts}))
	return contract.Outcome{Data: data}
}
