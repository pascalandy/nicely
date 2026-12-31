// Package jdupes provides local duplicate file scans and hash databases.
package jdupes

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/tui"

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
		"jdupes hardlink": handle, "jdupes split": handle,
		"jdupes index": handle, "jdupes clean": handle, "jdupes backup": handle,
	},
}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var f *client.Failure
	if errors.As(err, &f) {
		return f.Outcome
	}
	for cause, reason := range map[error]string{
		client.ErrLinked: "linked", client.ErrDevice: "cross_device", client.ErrMinimum: "bad_minimum", client.ErrExtension: "bad_extension",
		client.ErrAccess: "access", client.ErrEmpty: "empty", client.ErrName: "name",
	} {
		if errors.Is(err, cause) {
			return provider.Fail(call, contract.UsageInvalid, "jdupes."+reason, "jdupes."+reason+"_hint", nil)
		}
	}
	if errors.Is(err, client.ErrInput) {
		return provider.Fail(call, contract.UsageInvalid, "jdupes.invalid", "jdupes.input", nil)
	}
	return provider.Fail(call, contract.Runtime, "jdupes.failed", "jdupes.retry", nil)
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	folders := append([]string(nil), call.Args...)
	switch call.Path {
	case "jdupes index", "jdupes clean", "jdupes backup":
		folders = append([]string{call.Args[0]}, call.Lists["also"]...)
	}
	c := client.Client{Manifest: manifest, Folders: folders}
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
	switch call.Path {
	case "jdupes dedupe", "jdupes hardlink", "jdupes split":
		return change(ctx, call, c, m)
	}
	for _, group := range m.Groups {
		for i, path := range group {
			group[i] = client.DisplayPath(path)
		}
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

func change(ctx context.Context, call provider.Call, c client.Client, m client.Matches) contract.Outcome {
	action := strings.TrimPrefix(call.Path, "jdupes ")
	plan, err := c.Plan(ctx, m, action)
	if err != nil {
		return failure(call, err)
	}
	msg := call.Printer.T("jdupes.effect."+action, fields{"Total": m.Duplicates})
	if call.Flags["dry-run"] == "true" {
		provider.PrintLine(call, msg)
		return contract.Outcome{Data: fields{"dry_run": true, "duplicates": m.Duplicates, "pending_checks": []provider.PendingCheck{{ID: "filesystem." + action, Message: msg}}}}
	}
	if call.Flags["force"] != "true" {
		yes := false
		if call.Mode == contract.Interactive {
			yes, err = tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
				Question: call.Printer.T("jdupes.proceed", nil),
				Facts:    []tui.Fact{{Label: call.Printer.T("jdupes.effect_label", nil), Value: msg}},
				Choices:  call.Printer.T("confirm.choices", nil),
				Yes:      call.Printer.T("confirm.yes", nil),
			})
			if err != nil {
				return failure(call, err)
			}
		}
		if !yes {
			return provider.Fail(call, contract.ConfirmationRequired, "jdupes.effect."+action, "jdupes.force_hint", fields{"Total": m.Duplicates})
		}
	}
	if err := c.Apply(ctx, call, plan); err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jdupes.done", fields{"Total": m.Duplicates}))
	return contract.Outcome{Data: fields{"duplicates": m.Duplicates}}
}

func database(ctx context.Context, call provider.Call, c client.Client) contract.Outcome {
	output := call.Args[len(call.Args)-1]
	d := client.Database{Client: c, Output: platform.FileOutput{Path: output}}
	if call.Path != "jdupes index" {
		d.Input = call.Args[1]
		if d.Input == "" {
			return failure(call, client.ErrInput)
		}
	}
	if call.Path == "jdupes backup" {
		d.Backup = &platform.FileOutput{Path: output + ".bak"}
	}
	if err := d.Prepare(); err != nil {
		return failure(call, err)
	}
	data := fields{"output": output}
	var pending []provider.PendingCheck
	var planLines []string
	for _, out := range []*platform.FileOutput{&d.Output, d.Backup} {
		if out == nil {
			continue
		}
		if out == d.Backup {
			data["backup"] = out.Path
		}
		err := out.Check()
		if errors.Is(err, fs.ErrExist) {
			if call.Flags["force"] != "true" {
				if call.Flags["dry-run"] == "true" {
					return occupied(call, out.Path)
				}
				if ok, denied := provider.ConfirmOverwrite(ctx, call, out.Path); !ok {
					return denied
				}
			}
			out.Replace = true
			err = out.Check()
		}
		if err != nil {
			return failure(call, client.ErrInput)
		}
		if call.Flags["dry-run"] == "true" {
			planLines = append(planLines, call.Printer.T("jdupes.plan", fields{"Path": provider.Display(out.Path)}))
			check := provider.PendingWrite(call.Printer, out.Replace)[0]
			if out == d.Backup {
				check.ID = "backup." + check.ID
			}
			pending = append(pending, check)
		}
	}
	if call.Flags["dry-run"] == "true" {
		for _, line := range planLines {
			provider.PrintLine(call, line)
		}
		data["dry_run"] = true
		data["pending_checks"] = append(pending, provider.PendingCheck{ID: "database.verify", Message: call.Printer.T("jdupes.verify", nil)})
		return contract.Outcome{Data: data}
	}
	n, err := d.Publish(ctx, call)
	if errors.Is(err, fs.ErrExist) {
		path := output
		var pe *os.PathError
		if errors.As(err, &pe) && pe.Path != "" {
			path = pe.Path
		}
		return occupied(call, path)
	}
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jdupes.saved", fields{"Total": n, "Path": provider.Display(output)}))
	data["entries"] = n
	if d.Backup != nil {
		provider.PrintLine(call, call.Printer.T("jdupes.prior", fields{"Path": provider.Display(d.Backup.Path)}))
	}
	return contract.Outcome{Data: data}
}

func occupied(call provider.Call, path string) contract.Outcome {
	return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
}
