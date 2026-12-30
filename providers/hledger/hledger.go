// Package hledger exposes local plain-text accounting reports.
package hledger

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/hledger/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers}

type fields = map[string]any

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	c := client.Client{Manifest: manifest}
	r := c.Run(ctx, call, call.Flags["force"] == "true")
	if r.Code == contract.ConfirmationRequired {
		confirmCall := call
		if call.Flags["dry-run"] == "true" {
			confirmCall.Mode = contract.NonInteractive
		}
		ok, denied := provider.ConfirmOverwrite(ctx, confirmCall, call.Args[len(call.Args)-1])
		if !ok {
			return denied
		}
		r = c.Run(ctx, call, true)
	}
	if r.Failure != nil {
		return *r.Failure
	}
	if r.Code != "" {
		key := "runtime"
		switch r.Code {
		case client.Invalid:
			key = "input"
		case client.Conflict:
			key = "conflict"
		}
		return provider.Fail(call, r.Code, "hledger.error."+key, "hledger.hint."+key, nil)
	}
	if call.Path == "hledger import" || call.Path == "hledger catchup" {
		path := call.Args[len(call.Args)-1]
		data := fields{"output": path, "bytes_written": r.Size}
		key := "done"
		if call.Flags["dry-run"] == "true" {
			key = "plan"
			data = fields{"output": path, "dry_run": true, "overwrite": r.Overwrite, "pending_checks": provider.PendingWrite(call.Printer, r.Overwrite)}
		}
		provider.PrintLine(call, call.Printer.T("hledger.text."+key, fields{"Path": provider.Display(path)}))
		return contract.Outcome{Data: data}
	}
	if call.Path == "hledger check" {
		provider.PrintLine(call, call.Printer.T("hledger.text.valid", nil))
	} else if r.Report != "" {
		provider.PrintLine(call, call.Printer.T("hledger.text.report", fields{"Report": strings.TrimSuffix(r.Report, "\n")}))
	}
	return contract.Outcome{Data: fields{"report": r.Report, "lines": strings.Count(r.Report, "\n"), "bytes": len(r.Report)}}
}
