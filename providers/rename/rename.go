// Package rename gives new names to many local files at once through Nicely, with perl-rename.
package rename

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/rename/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the rename commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"rename preview": handlePreview,
		"rename git":     writer(client.Git, "rename.text.git"),
		"rename apply":   writer(client.Rename, "rename.text.apply"),
		"rename copy":    writer(client.Copy, "rename.text.copy"),
		"rename link":    writer(client.Link, "rename.text.link"),
		"rename replace": writer(client.Replace, "rename.text.replace"),
	},
}

type fields = map[string]any

func mapError(call provider.Call, err error) contract.Outcome {
	if e, ok := errors.AsType[*client.WrapError](err); ok {
		return e.Outcome
	}
	if e, ok := errors.AsType[*client.CodeError](err); ok {
		return provider.Fail(call, e.Code, "rename.error."+e.Text, "rename.hint."+e.Text, fields{
			"Path": provider.Display(e.Path), "Detail": provider.Display(e.Detail),
		})
	}
	if e, ok := errors.AsType[*client.OverwriteError](err); ok {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(e.Paths[0])})
	}
	if e, ok := errors.AsType[*client.UsageError](err); ok {
		return provider.Fail(call, contract.UsageInvalid, "rename.error.usage", "rename.hint."+e.Hint, fields{"Detail": i18n.Clip(e.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "rename.error.runtime", "rename.hint.runtime", fields{"Detail": provider.Display(err.Error())})
}

func request(call provider.Call, mode client.Mode) client.Request {
	on := func(flag string) bool { return call.Flags[flag] == "true" }
	find, hasFind := call.Flags["find"]
	replace, hasReplace := call.Flags["replace"]
	suffix, hasSuffix := call.Flags["backup-suffix"]
	return client.Request{
		Rule: client.Rule{
			Find: find, HasFind: hasFind, Replace: replace, HasReplace: hasReplace,
			Regex: on("regex"), All: on("all"), IgnoreCase: on("ignore-case"), Case: call.Flags["case"],
		},
		Files: call.Args, Mode: mode, Suffix: suffix, HasSuffix: hasSuffix, Force: on("force"),
	}
}

// answer gives the data that each command shares, and prints one line per file.
func answer(call provider.Call, p client.Plan) fields {
	changes := make([]fields, 0, len(p.Changes))
	for _, c := range p.Changes {
		item := fields{"from": c.From, "to": c.To, "occupied": c.Occupied}
		id := "rename.text.change"
		if c.Occupied {
			id = "rename.text.change_occupied"
		}
		if c.Backup != "" {
			item["backup"], id = c.Backup, "rename.text.change_backup"
		}
		changes = append(changes, item)
		provider.PrintLine(call, call.Printer.T(id, fields{
			"From": provider.Display(c.From), "To": provider.Display(c.To), "Backup": provider.Display(c.Backup),
		}))
	}
	return fields{"changed": len(p.Changes), "unchanged": p.Unchanged, "changes": changes}
}

func handlePreview(ctx context.Context, call provider.Call) contract.Outcome {
	p, err := client.Client{Manifest: manifest}.Plan(ctx, call, request(call, client.Rename))
	if err != nil {
		return mapError(call, err)
	}
	data := answer(call, p)
	data["occupied"] = p.Occupied
	provider.PrintLine(call, call.Printer.N("rename.text.preview", len(p.Changes), fields{"Unchanged": p.Unchanged}))
	return contract.Outcome{Data: data}
}

// writer makes the handler of a command that adds names. text is the catalog ID of its last line.
func writer(mode client.Mode, text string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		c, r := client.Client{Manifest: manifest}, request(call, mode)
		dryRun := call.Flags["dry-run"] == "true"
		last := text
		p, err := c.Plan(ctx, call, r)
		if err != nil {
			return mapError(call, err)
		}
		if err := p.Writable(); err != nil {
			return mapError(call, err)
		}
		err = p.Consent()
		if occupied, ok := errors.AsType[*client.OverwriteError](err); ok && !dryRun {
			for _, path := range occupied.Paths {
				if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
					return denied
				}
			}
			p.Accept()
			err = nil
		}
		if err == nil && mode == client.Git {
			err = c.GitMove(ctx, call, p, dryRun)
		} else if err == nil && !dryRun {
			err = c.Apply(ctx, call, p)
		}
		if err != nil {
			return mapError(call, err)
		}
		data := answer(call, p)
		if mode == client.Replace {
			data["backups"], data["numbered"] = p.Occupied, !r.HasSuffix
		}
		if dryRun {
			data["dry_run"], data["overwrite"] = true, p.Occupied > 0
			data["pending_checks"] = provider.PendingWrite(call.Printer, p.Occupied > 0)
			last = "rename.text.plan"
		}
		provider.PrintLine(call, call.Printer.N(last, len(p.Changes), fields{"Unchanged": p.Unchanged}))
		return contract.Outcome{Data: data}
	}
}
