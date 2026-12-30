// Package khal exposes local calendar queries and event imports.
package khal

import (
	"context"
	"embed"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/khal/client"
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
	"khal list": handle, "khal at": handle, "khal search": handle, "khal new": handle, "khal import": handle, "khal printics": handle, "khal printcalendars": handle, "khal calendar": handle,
}}

type fields = map[string]any

func finishError(call provider.Call, r client.Result, problem *contract.Outcome) contract.Outcome {
	if len(r.Outputs) > 0 {
		problem.Data = fields{"outputs": r.Outputs, "count": r.Count, "overwrite": r.Overwrite, "output": r.Outputs[0], "timezone": "UTC"}
		if !call.JSON && call.Stderr != nil {
			for _, path := range r.Outputs {
				_, _ = fmt.Fprintln(call.Stderr, call.Printer.T("khal.saved", fields{"Path": provider.Display(path)}))
			}
		}
	}
	return *problem
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	r, problem := (client.Client{Manifest: manifest}).Run(ctx, call)
	if problem != nil {
		return finishError(call, r, problem)
	}
	data := fields{"count": r.Count}
	if call.Path != "khal printcalendars" {
		provider.PrintLine(call, call.Printer.T("khal.utc", nil))
	}
	if r.Skipped != nil {
		data["complete"] = len(r.Skipped) == 0
		data["skipped"] = r.Skipped
		for _, file := range r.Skipped {
			provider.PrintLine(call, call.Printer.T("khal.skipped", fields{"Path": provider.Display(file)}))
		}
	}
	switch {
	case len(r.Outputs) > 0:
		key := "khal.saved"
		if call.Flags["dry-run"] == "true" {
			key = "khal.plan"
			data = fields{"dry_run": true, "pending_checks": provider.PendingWrite(call.Printer, r.Overwrite)}
		}
		data["output"] = r.Outputs[0]
		data["outputs"] = r.Outputs
		data["overwrite"] = r.Overwrite
		for _, path := range r.Outputs {
			provider.PrintLine(call, call.Printer.T(key, fields{"Path": provider.Display(path)}))
		}
	case r.Events != nil:
		data["events"] = r.Events
		provider.PrintLine(call, call.Printer.T("khal.matches", fields{"Count": r.Count}))
		for _, ev := range r.Events {
			provider.PrintLine(call, call.Printer.T("khal.event", fields{"Start": ev.Start, "End": ev.End, "Title": provider.Display(ev.Title)}))
		}
	default:
		data["text"] = r.Text
		if r.Text == "" {
			break
		}
		provider.PrintLine(call, call.Printer.T("khal.view", fields{"Text": strings.Map(func(c rune) rune {
			if c < 32 && c != '\n' && c != '\t' {
				return -1
			}
			return c
		}, r.Text)}))
	}
	if call.Path != "khal printcalendars" {
		data["timezone"] = "UTC"
	}
	return contract.Outcome{Data: data}
}
