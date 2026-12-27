// Package singlefile captures local HTML pages with Chromium.
package singlefile

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/singlefile/client"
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
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"singlefile batch": write, "singlefile crawl": write, "singlefile save": write, "singlefile dump": read}}

type fields = map[string]any

func failure(c provider.Call, err error) contract.Outcome {
	var f *client.Failure
	switch {
	case errors.As(err, &f):
		return f.Outcome
	case errors.Is(err, client.ErrUsage):
		return provider.Fail(c, contract.UsageInvalid, "singlefile.usage", "singlefile.retry", nil)
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(c, client.Conflict, "singlefile.conflict", "singlefile.inspect", nil)
	}
	return provider.Fail(c, contract.Runtime, "singlefile.runtime", "singlefile.check", nil)
}

func read(ctx context.Context, c provider.Call) contract.Outcome {
	api := client.Client{Manifest: manifest}
	if err := api.Check(ctx, c); err != nil {
		return failure(c, err)
	}
	html, err := api.Capture(ctx, c, "")
	if err != nil {
		return failure(c, err)
	}
	provider.PrintLine(c, c.Printer.T("singlefile.line", fields{"Value": string(html)}))
	return contract.Outcome{Data: fields{"html": string(html), "bytes": len(html)}}
}

func write(ctx context.Context, c provider.Call) contract.Outcome {
	api := client.Client{Manifest: manifest}
	if err := api.Check(ctx, c); err != nil {
		return failure(c, err)
	}
	path := c.Args[1]
	dry := c.Flags["dry-run"] == "true"
	res, err := api.Save(ctx, c, c.Flags["force"] == "true")
	if errors.Is(err, fs.ErrExist) {
		// Only an existing file identified before publication can be confirmed here.
		if dry || !res.Overwrite {
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
		}
		if ok, denied := provider.ConfirmOverwrite(ctx, c, path); !ok {
			return denied
		}
		res, err = api.Save(ctx, c, true)
	}
	if err != nil {
		return failure(c, err)
	}
	data := fields{"output": path}
	key := "singlefile.done"
	if dry {
		key = "singlefile.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(c.Printer, res.Overwrite)
	} else {
		data["bytes_written"] = res.Bytes
		if res.Pages > 0 {
			data["pages"] = res.Pages
		}
	}
	provider.PrintLine(c, c.Printer.T(key, fields{"Path": provider.Display(path)}))
	return contract.Outcome{Data: data}
}
