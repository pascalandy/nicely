// Package gocli exposes the local Go toolchain.
package gocli

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/go/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers one handler for each supported Go operation.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for path, op := range client.Operations {
		h[path] = func(ctx context.Context, c provider.Call) contract.Outcome {
			plan, problem := op.Prepare(ctx, c, manifest)
			if problem != nil {
				return *problem
			}
			if plan.Output != "" {
				fields := map[string]any{"Path": provider.Display(plan.Output)}
				if c.Flags["dry-run"] == "true" {
					provider.PrintLine(c, c.Printer.T("go.plan", fields))
					return contract.Outcome{Data: map[string]any{"dry_run": true, "output": plan.Output, "pending_checks": []provider.PendingCheck{{ID: "execution", Message: c.Printer.T("go.pending")}}}}
				}
				if c.Flags["force"] != "true" {
					if c.Mode != contract.Interactive {
						return provider.Fail(c, contract.ConfirmationRequired, "go.trust", "go.confirm", nil)
					}
					if yes, no := provider.ConfirmOverwrite(ctx, c, c.Path+" "+provider.Display(c.Args[0])); !yes {
						return no
					}
				}
			}
			result, issue := plan.Run(ctx, c)
			if issue != nil {
				return *issue
			}
			lines := 0
			if result != "" {
				lines = strings.Count(result, "\n") + 1
			}
			data := map[string]any{"report": result, "bytes": len(result), "lines": lines}
			if pct, ok := plan.Coverage(result); ok {
				data["coverage_percent"] = pct
			}
			if plan.Output != "" {
				data["output"] = plan.Output
				provider.PrintLine(c, c.Printer.T("go.saved", map[string]any{"Path": provider.Display(plan.Output)}))
			}
			if result != "" {
				provider.PrintLine(c, provider.Display(result))
			}
			return contract.Outcome{Data: data}
		}
	}
	return h
}
