// Package keepassxc provides local KeePassXC database commands.
package keepassxc

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/keepassxc/client"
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

func failure(call provider.Call, err error) contract.Outcome {
	f := client.Failure{Code: contract.Runtime}
	errors.As(err, &f)
	key := map[contract.Code]string{client.Collision: "collision", client.Empty: "empty", client.Incomplete: "incomplete", client.Exists: "exists", client.Unlock: "unlock", client.Missing: "missing", contract.UsageInvalid: "invalid", contract.Runtime: "runtime"}[f.Code]
	return provider.Fail(call, f.Code, "keepassxc."+key, "keepassxc."+key+"_hint", nil)
}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	c, stop := client.New(ctx, call, manifest)
	if stop != nil {
		return *stop
	}
	if err := c.Prepare(call.Flags["password-file"]); err != nil {
		return failure(call, err)
	}
	path := c.Output.Path
	if path == "" {
		r, err := c.Read()
		if ctx.Err() != nil {
			return c.Signal()
		}
		if err != nil {
			return failure(call, err)
		}
		provider.PrintLine(call, call.Printer.T("keepassxc.read", fields{"Value": strconv.QuoteToGraphic(r.Value)}))
		return contract.Outcome{Data: fields{"value": r.Value, "count": r.Count, "characters": len([]rune(r.Value))}}
	}
	data := fields{"Path": provider.Display(path)}
	if call.Flags["dry-run"] == "true" {
		pending := append(provider.PendingWrite(call.Printer, false), provider.PendingCheck{ID: "keepassxc.verify", Message: call.Printer.T("keepassxc.pending")})
		provider.PrintLine(call, call.Printer.T("keepassxc.plan", data))
		return contract.Outcome{Data: fields{"dry_run": true, "output": path, "pending_checks": pending}}
	}
	n, err := c.Write()
	if ctx.Err() != nil {
		return c.Signal()
	}
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("keepassxc.saved", data))
	return contract.Outcome{Data: fields{"output": path, "bytes_written": n, "entries": c.Stats.Entries, "groups": c.Stats.Groups, "attachments": c.Stats.Attachments, "changed": c.Stats.Changed}}
}
