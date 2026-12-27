// Package svgo exposes local SVG optimization and plugin discovery.
package svgo

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/svgo/client"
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
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"svgo optimize": write, "svgo uri": read, "svgo folder": read, "svgo plugins": read}}

type fields = map[string]any

func failure(c provider.Call, err error) contract.Outcome {
	var f *client.Failure
	switch {
	case errors.As(err, &f):
		return f.Outcome
	case errors.Is(err, client.ErrInvalid):
		return provider.Fail(c, client.Invalid, "svgo.invalid", "svgo.fix", nil)
	case errors.Is(err, client.ErrUsage):
		return provider.Fail(c, contract.UsageInvalid, "svgo.usage", "svgo.retry", nil)
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(c, client.Conflict, "svgo.conflict", "svgo.inspect", nil)
	}
	return provider.Fail(c, contract.Runtime, "svgo.runtime", "svgo.check", nil)
}

func read(ctx context.Context, c provider.Call) contract.Outcome {
	api := client.Client{Manifest: manifest}
	if err := api.Check(ctx, c); err != nil {
		return failure(c, err)
	}
	switch c.Path {
	case "svgo plugins":
		names, err := api.Plugins(ctx, c)
		if err != nil {
			return failure(c, err)
		}
		for _, n := range names {
			provider.PrintLine(c, c.Printer.T("svgo.line", fields{"Value": n}))
		}
		return contract.Outcome{Data: fields{"count": len(names), "plugins": names}}
	case "svgo folder":
		drawings, err := api.Folder(ctx, c, c.Args[0])
		if err != nil {
			return failure(c, err)
		}
		for _, d := range drawings {
			provider.PrintLine(c, c.Printer.T("svgo.drawing", fields{"Path": provider.Display(d.Path), "Value": d.SVG}))
		}
		return contract.Outcome{Data: fields{"count": len(drawings), "drawings": drawings}}
	default:
		uri, err := api.URI(ctx, c, c.Args[0])
		if err != nil {
			return failure(c, err)
		}
		provider.PrintLine(c, c.Printer.T("svgo.line", fields{"Value": uri}))
		return contract.Outcome{Data: fields{"bytes": len(uri), "uri": uri}}
	}
}

func write(ctx context.Context, c provider.Call) contract.Outcome {
	api := client.Client{Manifest: manifest}
	if err := api.Check(ctx, c); err != nil {
		return failure(c, err)
	}
	path := c.Args[1]
	dry := c.Flags["dry-run"] == "true"
	res, err := api.Optimize(ctx, c, c.Flags["force"] == "true")
	if errors.Is(err, fs.ErrExist) {
		// Only an existing file identified before publication can be confirmed here.
		if dry || !res.Overwrite {
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
		}
		if ok, denied := provider.ConfirmOverwrite(ctx, c, path); !ok {
			return denied
		}
		res, err = api.Optimize(ctx, c, true)
	}
	if err != nil {
		return failure(c, err)
	}
	data := fields{"output": path}
	key := "svgo.done"
	if dry {
		key = "svgo.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(c.Printer, res.Overwrite)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(c, c.Printer.T(key, fields{"Path": provider.Display(path)}))
	return contract.Outcome{Data: data}
}
