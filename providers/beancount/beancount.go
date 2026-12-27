// Package beancount exposes trusted ledger checks, reports and file creation.
package beancount

import (
	"context"
	"embed"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/beancount/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the Beancount commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"beancount check": read, "beancount context": read, "beancount linked": read, "beancount region": read, "beancount missing-open": read,
	"beancount directories": read,
	"beancount format":      write, "beancount example": write,
}}

type fields = map[string]any

func read(ctx context.Context, c provider.Call) contract.Outcome {
	job := strings.TrimPrefix(c.Path, "beancount ")
	r, problem := client.Read(ctx, c, manifest, job)
	if problem != nil {
		return *problem
	}
	path := c.Args[0]
	data := fields{"Path": provider.Display(path)}
	if job == "check" {
		provider.PrintLine(c, c.Printer.T("beancount.checked", data))
		for _, d := range r.Diagnostics {
			provider.PrintLine(c, fmt.Sprintf("%s:%d: %s", provider.Display(d.Filename), d.Line, provider.Display(d.Message)))
		}
		return contract.Outcome{Data: fields{"ledger": path, "valid": len(r.Diagnostics) == 0, "diagnostics": r.Diagnostics, "count": len(r.Diagnostics)}}
	}
	provider.PrintLine(c, c.Printer.T("beancount.report", data))
	provider.PrintLine(c, strings.TrimSuffix(r.Text, "\n"))
	return contract.Outcome{Data: fields{"ledger": path, "report": r.Text, "lines": strings.Count(r.Text, "\n")}}
}

func write(ctx context.Context, c provider.Call) contract.Outcome {
	job := strings.TrimPrefix(c.Path, "beancount ")
	plan, problem := client.Prepare(ctx, c, manifest, job)
	if problem != nil {
		return *problem
	}
	path := plan.Output.Path
	data := fields{"Path": provider.Display(path)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("beancount.plan", data))
		return contract.Outcome{Data: fields{"dry_run": true, "output": path, "overwrite": plan.Occupied, "pending_checks": provider.PendingWrite(c.Printer, plan.Occupied)}}
	}
	if plan.Occupied {
		if c.Flags["force"] != "true" {
			if ok, denied := provider.ConfirmOverwrite(ctx, c, path); !ok {
				return denied
			}
		}
		plan.Output.Replace = true
	}
	size, problem := plan.Publish(ctx, c)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(c, c.Printer.T("beancount.done", data))
	result := fields{"output": path, "bytes_written": size}
	if job == "example" {
		result["seed"] = plan.Seed
	}
	return contract.Outcome{Data: result}
}
