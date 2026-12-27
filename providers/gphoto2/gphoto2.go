// Package gphoto2 exposes camera discovery and Directory Browse file operations.
package gphoto2

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/gphoto2/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the camera commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"gphoto2 camera detect": handle("auto-detect"),
	"gphoto2 camera list":   handle("list-cameras"),
	"gphoto2 port list":     handle("list-ports"),
	"gphoto2 folder list":   handle("list-folders"),
	"gphoto2 file list":     handle("list-files"),
	"gphoto2 file count":    handle("num-files"),
	"gphoto2 file info":     handle("show-info"),
	"gphoto2 file download": handle("get-file"),
	"gphoto2 file import":   handle("get-all-files"),
	"gphoto2 file upload":   handle("upload-file"),
	"gphoto2 folder create": handle("mkdir"),
	"gphoto2 folder delete": handle("rmdir"),
	"gphoto2 file delete":   handle("delete-file"),
}}

type fields = map[string]any

func handle(op string) provider.Handler {
	return func(ctx context.Context, c provider.Call) contract.Outcome {
		r := client.Request{Operation: op, Args: c.Args, Force: c.Flags["force"] == "true", Dry: c.Flags["dry-run"] == "true", Manifest: manifest}
		res, err := client.Run(ctx, c, r)
		if errors.Is(err, fs.ErrExist) && op == "get-file" && !r.Force {
			if r.Dry {
				return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(res.Target)})
			}
			if ok, denied := provider.ConfirmOverwrite(ctx, c, res.Target); !ok {
				return denied
			}
			r.Force = true
			res, err = client.Run(ctx, c, r)
		}
		switch {
		case res.Problem != nil:
			return *res.Problem
		case errors.Is(err, client.ErrInvalid):
			return provider.Fail(c, contract.UsageInvalid, "gphoto2.invalid", "gphoto2.hint", nil)
		case errors.Is(err, client.ErrOccupied):
			return provider.Fail(c, contract.UsageInvalid, "gphoto2.occupied", "gphoto2.choose", nil)
		case errors.Is(err, client.ErrConfirm):
			return provider.Fail(c, contract.ConfirmationRequired, "gphoto2.delete", "gphoto2.force", fields{"Path": provider.Display(res.Target)})
		case err != nil:
			return provider.Fail(c, contract.Runtime, "gphoto2.runtime", "gphoto2.recover", nil)
		}
		action := c.Printer.T("gphoto2.command." + op)
		if r.Dry {
			checks := []provider.PendingCheck{{ID: "camera.change", Message: c.Printer.T("gphoto2.pending")}}
			if op == "get-file" || op == "get-all-files" {
				checks = provider.PendingWrite(c.Printer, r.Force)
			}
			provider.PrintLine(c, c.Printer.T("gphoto2.plan", fields{"Action": action, "Target": provider.Display(res.Target)}))
			return contract.Outcome{Data: fields{"dry_run": true, "target": res.Target, "pending_checks": checks}}
		}
		provider.PrintLine(c, c.Printer.T("gphoto2.done", fields{"Action": action, "Total": res.Count}))
		if res.Report != "" {
			provider.PrintLine(c, res.Report)
		}
		data := fields{"count": res.Count, "report": res.Report}
		if op == "auto-detect" || op == "list-cameras" || op == "list-ports" {
			data["available"] = res.Count > 0
		}
		return contract.Outcome{Data: data}
	}
}
