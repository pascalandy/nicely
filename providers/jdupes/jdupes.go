// Package jdupes provides local duplicate file scans and hash databases.
package jdupes

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"runtime"

	"github.com/pascalandy/nicely/providers/jdupes/client"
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

var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"jdupes find": handle, "jdupes report": handle, "jdupes summary": handle,
		"jdupes unique": handle, "jdupes check": handle, "jdupes dedupe": handle,
		"jdupes index": handle, "jdupes clean": handle, "jdupes backup": handle,
	},
}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var f *client.Failure
	if errors.As(err, &f) {
		return f.Outcome
	}
	if errors.Is(err, client.ErrInput) {
		return provider.Fail(call, contract.UsageInvalid, "jdupes.invalid", "jdupes.input", nil)
	}
	return provider.Fail(call, contract.Runtime, "jdupes.failed", "jdupes.retry", nil)
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	c := client.Client{Manifest: manifest, Folder: call.Args[0]}
	if err := c.Check(ctx, call); err != nil {
		return failure(call, err)
	}
	switch call.Path {
	case "jdupes index", "jdupes clean", "jdupes backup":
		return database(ctx, call, c)
	case "jdupes unique":
		paths, err := c.Unique(ctx, call)
		if err != nil {
			return failure(call, err)
		}
		printPaths(call, paths)
		provider.PrintLine(call, call.Printer.T("jdupes.total", fields{"Total": len(paths)}))
		return contract.Outcome{Data: fields{"paths": paths, "count": len(paths)}}
	}
	m, err := c.Scan(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	if call.Path == "jdupes dedupe" {
		return dedupe(ctx, call, c, m)
	}
	data := fields{"sets": len(m.Groups)}
	if call.Path == "jdupes check" {
		data["found"] = m.Duplicates > 0
	} else if call.Path != "jdupes find" {
		data["duplicates"] = m.Duplicates
		data["bytes"] = m.Bytes
	}
	if call.Path == "jdupes find" || call.Path == "jdupes report" {
		data["groups"] = m.Groups
		for i, group := range m.Groups {
			provider.PrintLine(call, call.Printer.T("jdupes.group", fields{"Number": i + 1}))
			printPaths(call, group)
		}
	}
	provider.PrintLine(call, call.Printer.T("jdupes.totals", fields{"Sets": len(m.Groups), "Copies": m.Duplicates, "Bytes": m.Bytes}))
	return contract.Outcome{Data: data}
}

func printPaths(call provider.Call, paths []string) {
	for _, path := range paths {
		provider.PrintLine(call, provider.Display(path))
	}
}

func dedupe(ctx context.Context, call provider.Call, c client.Client, m client.Matches) contract.Outcome {
	if runtime.GOOS != "linux" {
		return provider.Fail(call, contract.UsageInvalid, "jdupes.linux", "jdupes.linux_hint", nil)
	}
	if call.Flags["dry-run"] == "true" {
		msg := call.Printer.T("jdupes.pending", nil)
		provider.PrintLine(call, msg)
		return contract.Outcome{Data: fields{"dry_run": true, "duplicates": m.Duplicates, "pending_checks": []provider.PendingCheck{{ID: "filesystem.dedupe", Message: msg}}}}
	}
	if call.Flags["force"] != "true" && m.Duplicates > 0 {
		if ok, out := provider.ConfirmOverwrite(ctx, call, c.Folder); !ok {
			return out
		}
	}
	if err := c.Dedupe(ctx, call, m); err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jdupes.shared", fields{"Total": m.Duplicates}))
	return contract.Outcome{Data: fields{"duplicates": m.Duplicates}}
}

func database(ctx context.Context, call provider.Call, c client.Client) contract.Outcome {
	output := call.Args[len(call.Args)-1]
	d := client.Database{Client: c, Output: platform.FileOutput{Path: output}, Backup: call.Path == "jdupes backup"}
	if call.Path != "jdupes index" {
		d.Input = call.Args[1]
	}
	err := d.Prepare()
	if errors.Is(err, fs.ErrExist) {
		if call.Flags["force"] != "true" {
			if call.Flags["dry-run"] == "true" {
				return occupied(call, output)
			}
			if ok, out := provider.ConfirmOverwrite(ctx, call, output); !ok {
				return out
			}
		}
		d.Output.Replace = true
		err = d.Output.Check()
	}
	if err != nil {
		return failure(call, client.ErrInput)
	}
	if call.Flags["dry-run"] == "true" {
		provider.PrintLine(call, call.Printer.T("jdupes.plan", fields{"Path": provider.Display(output)}))
		pending := append(provider.PendingWrite(call.Printer, d.Output.Replace), provider.PendingCheck{ID: "database.verify", Message: call.Printer.T("jdupes.verify", nil)})
		return contract.Outcome{Data: fields{"dry_run": true, "output": output, "pending_checks": pending}}
	}
	n, err := d.Publish(ctx, call)
	if errors.Is(err, fs.ErrExist) {
		return occupied(call, output)
	}
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jdupes.saved", fields{"Total": n, "Path": provider.Display(output)}))
	return contract.Outcome{Data: fields{"entries": n, "output": output}}
}

func occupied(call provider.Call, path string) contract.Outcome {
	return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
}
