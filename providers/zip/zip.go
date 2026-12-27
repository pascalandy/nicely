// Package zip exposes local Info-ZIP operations.
package zip

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/zip/client"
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
	"zip create": handle, "zip change": handle, "zip remove": handle, "zip list": handle, "zip check": handle, "zip test": handle, "zip entry": handle, "zip extract": handle,
}}

type fields = map[string]any

func failure(c provider.Call, e error) contract.Outcome {
	switch {
	case errors.Is(e, client.ErrInvalidInput):
		return provider.Fail(c, "ZIP_INVALID_INPUT", "zip.invalid", "zip.invalid_hint", nil)
	case errors.Is(e, client.ErrOccupied):
		return provider.Fail(c, "ZIP_OUTPUT_EXISTS", "zip.occupied", "zip.occupied_hint", nil)
	default:
		return provider.Fail(c, contract.Runtime, "zip.failed", "zip.retry", nil)
	}
}

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	a := c.Args
	j := client.Job{Op: strings.TrimPrefix(c.Path, "zip "), Manifest: manifest}
	switch j.Op {
	case "create":
		j.Output, j.Item = a[0], a[1]
	case "change", "remove":
		j.Archive, j.Output, j.Item = a[0], a[1], a[2]
	case "entry":
		j.Archive, j.Item = a[0], a[1]
	case "extract":
		j.Archive, j.Output = a[0], a[1]
	default:
		j.Archive = a[0]
	}
	bad, e := j.Prepare(ctx, c)
	if bad != nil {
		return *bad
	}
	if e != nil {
		return failure(c, e)
	}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("zip.plan", fields{"Path": provider.Display(j.Output)}))
		return contract.Outcome{Data: fields{"dry_run": true, "output": j.Output, "pending_checks": provider.PendingWrite(c.Printer, j.Replace)}}
	}
	if j.Replace && c.Flags["force"] != "true" {
		if ok, no := provider.ConfirmOverwrite(ctx, c, j.Output); !ok {
			return no
		}
	}
	count := len(j.Names)
	data := fields{}
	switch {
	case j.Op == "extract":
		bad, e = j.Extract(ctx, c)
	case j.Output != "":
		count, bad, e = j.Write(ctx, c)
	default:
		var b []byte
		b, bad, e = j.Read(ctx, c)
		if bad == nil && e == nil {
			switch j.Op {
			case "entry":
				encoded := base64.StdEncoding.EncodeToString(b)
				data["base64"], data["bytes"] = encoded, len(b)
				if encoded != "" {
					provider.PrintLine(c, c.Printer.T("zip.value", fields{"Value": encoded}))
				}
			case "list":
				data["entries"] = j.Names
				for _, n := range j.Names {
					provider.PrintLine(c, c.Printer.T("zip.value", fields{"Value": provider.Display(n)}))
				}
			}
		}
	}
	if bad != nil {
		return *bad
	}
	if e != nil {
		return failure(c, e)
	}
	data["count"] = count
	if j.Op != "entry" && j.Op != "list" {
		provider.PrintLine(c, c.Printer.N("zip.done", count, fields{"Action": j.Op, "Count": count}))
	}
	return contract.Outcome{Data: data}
}
