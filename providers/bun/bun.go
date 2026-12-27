// Package bun exposes local builds and package inspection through Nicely.
package bun

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/bun/client"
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
	"bun install": local("install"), "bun add": local("add"), "bun remove": local("remove"), "bun update": local("update"),
	"bun build": write("build"), "bun compile": write("compile"), "bun pack": write("pack"), "bun list": list,
}}

type fields = map[string]any

func write(op string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := client.Request{Operation: op, Input: "package.json", Output: call.Args[len(call.Args)-1], DryRun: call.Flags["dry-run"] == "true"}
		if op != "pack" {
			r.Input = call.Args[0]
		}
		n, problem := (client.Client{Manifest: manifest}).Write(ctx, call, r)
		if problem != nil {
			return *problem
		}
		data := fields{"output": r.Output}
		key := "bun.saved"
		if r.DryRun {
			key = "bun.plan"
			data["dry_run"] = true
			data["pending_checks"] = provider.PendingWrite(call.Printer, false)
		} else {
			data["bytes_written"] = n
		}
		provider.PrintLine(call, call.Printer.T(key, fields{"Path": provider.Display(r.Output)}))
		return contract.Outcome{Data: data}
	}
}

func list(ctx context.Context, call provider.Call) contract.Outcome {
	items, problem := (client.Client{Manifest: manifest}).List(ctx, call)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(call, call.Printer.T("bun.count", fields{"Total": len(items)}))
	for _, item := range items {
		provider.PrintLine(call, provider.Display(item))
	}
	return contract.Outcome{Data: fields{"packages": items, "count": len(items)}}
}

func local(op string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		result, problem := (client.Client{Manifest: manifest}).Local(ctx, call, op)
		if problem != nil {
			return *problem
		}
		output := call.Args[len(call.Args)-1]
		data := fields{"output": output}
		key := "bun.saved"
		if call.Flags["dry-run"] == "true" {
			key = "bun.plan"
			data["dry_run"] = true
			data["pending_checks"] = provider.PendingWrite(call.Printer, false)
		} else if op != "install" {
			data["name"] = result.Name
			data["before"] = result.Before
			data["after"] = result.After
			data["version_changed"] = result.Before != result.After
			data["installed_after"] = result.After != ""
		}
		provider.PrintLine(call, call.Printer.T(key, fields{"Path": provider.Display(output)}))
		return contract.Outcome{Data: data}
	}
}
