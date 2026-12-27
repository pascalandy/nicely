// Package mat2 exposes local metadata inspection and removal.
package mat2

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/mat2/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers mat2 commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"mat2 show": handle, "mat2 formats": handle, "mat2 dependencies": handle,
	"mat2 clean": handle, "mat2 lightweight": handle, "mat2 inplace": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	r := client.Request{Manifest: manifest, Job: strings.TrimPrefix(c.Path, "mat2 "), Policy: c.Flags["unknown-members"], Force: c.Flags["force"] == "true", Dry: c.Flags["dry-run"] == "true"}
	if len(c.Args) > 0 {
		r.Input = c.Args[0]
	}
	if len(c.Args) > 1 {
		r.Output = c.Args[1]
	}
	if r.Job == "inplace" {
		r.Output = r.Input
	}
	res, p := r.Run(ctx, c)
	if res.Overwrite && p != nil && !r.Dry && !r.Force && len(p.Errors) > 0 && p.Errors[0].Code == contract.ConfirmationRequired {
		ok, denied := provider.ConfirmOverwrite(ctx, c, r.Output)
		if !ok {
			return denied
		}
		r.Force = true
		res, p = r.Run(ctx, c)
	}
	if p != nil {
		return *p
	}
	if res.Report != "" {
		provider.PrintLine(c, c.Printer.T("mat2.report", fields{"Report": res.Report}))
		return contract.Outcome{Data: fields{"report": res.Report, "count": res.Count}}
	}
	if r.Dry {
		provider.PrintLine(c, c.Printer.T("mat2.plan", fields{"Path": provider.Display(r.Output)}))
		return contract.Outcome{Data: fields{"dry_run": true, "output": r.Output, "overwrite": res.Overwrite, "pending_checks": provider.PendingWrite(c.Printer, res.Overwrite)}}
	}
	provider.PrintLine(c, c.Printer.T("mat2.saved", fields{"Size": c.Printer.Size(res.Size), "Path": provider.Display(r.Output)}))
	return contract.Outcome{Data: fields{"output": r.Output, "bytes_written": res.Size}}
}
