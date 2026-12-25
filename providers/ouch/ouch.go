// Package ouch packs, unpacks, and lists local archives of many formats through Nicely.
package ouch

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/ouch/client"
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

// Provider registers the ouch commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ouch compress":   handleCompress,
		"ouch decompress": handleDecompress,
		"ouch list":       handleList,
		"ouch tree":       handleTree,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

// declined carries the answer to a refused question through the client.
type declined struct{ outcome contract.Outcome }

func (declined) Error() string { return "declined" }

func mapError(call provider.Call, err error) contract.Outcome {
	if wrapped, ok := errors.AsType[*client.WrapError](err); ok {
		return wrapped.Outcome
	}
	if no, ok := errors.AsType[declined](err); ok {
		return no.outcome
	}
	if e, ok := errors.AsType[*client.CodeError](err); ok {
		return provider.Fail(call, e.Code, "ouch.error."+e.Text, "ouch.hint."+e.Text, fields{
			"Path": provider.Display(e.Path), "Detail": provider.Display(e.Detail),
		})
	}
	if e, ok := errors.AsType[*client.OverwriteError](err); ok {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(e.Path)})
	}
	if e, ok := errors.AsType[*client.UsageError](err); ok {
		return provider.Fail(call, contract.UsageInvalid, "ouch.error.usage", "ouch.hint."+e.Hint, fields{"Detail": i18n.Clip(e.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "ouch.error.system", "ouch.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func usage(hint, detail string) error { return &client.UsageError{Hint: hint, Detail: detail} }

func reading(call provider.Call) (client.Reading, error) {
	r := client.Reading{Format: call.Flags["format"], PasswordFile: call.Flags["password-file"]}
	if raw, set := call.Flags["max-bytes"]; set {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 {
			return r, usage("max_bytes", "invalid --max-bytes value")
		}
		r.MaxBytes = n
	}
	return r, nil
}

func (a answer) totals(t client.Totals) answer {
	a.data["files"], a.data["folders"], a.data["links"] = t.Files, t.Folders, t.Links
	return a
}

// answer joins the JSON data with the text of the same result.
type answer struct {
	call provider.Call
	data fields
}

// say prints the text whose plural form follows the count.
func (a answer) say(id string, count int, more fields) contract.Outcome {
	provider.PrintLine(a.call, a.call.Printer.N(id, count, more))
	return contract.Outcome{Data: a.data}
}

func handleCompress(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.CompressRequest{
		Format: call.Flags["format"], Fast: on(call, "fast"), Slow: on(call, "slow"),
		FollowSymlinks: on(call, "follow-symlinks"), SkipHidden: on(call, "skip-hidden"), Gitignore: on(call, "gitignore"),
		Force: on(call, "force"), DryRun: on(call, "dry-run"),
	}
	if len(call.Args) < 2 {
		return mapError(call, usage("input", "give the output and one input or more"))
	}
	r.Output, r.Inputs = call.Args[0], call.Args[1:]
	set := 0
	if raw, ok := call.Flags["level"]; ok {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return mapError(call, usage("level", "invalid --level value"))
		}
		r.Level = &n
		set++
	}
	if r.Fast {
		set++
	}
	if r.Slow {
		set++
	}
	if set > 1 {
		return mapError(call, usage("level", "give one of --level, --fast, and --slow"))
	}
	res, err := newClient().Compress(ctx, call, r)
	if _, occupied := errors.AsType[*client.OverwriteError](err); occupied && !r.DryRun && !r.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, r.Output)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = newClient().Compress(ctx, call, r)
	}
	if err != nil {
		return mapError(call, err)
	}
	a := answer{call, fields{
		"output": r.Output, "format": res.Format, "input_bytes": res.Bytes, "follow_symlinks": r.FollowSymlinks, "skipped": res.Skipped,
	}}.totals(res.Totals)
	text := fields{"Output": provider.Display(r.Output), "Format": res.Format, "Size": call.Printer.Size(res.Written)}
	if r.DryRun {
		a.data["dry_run"], a.data["overwrite"] = true, res.Overwrite
		a.data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		return a.say("ouch.text.compress_plan", res.Files, text)
	}
	a.data["bytes_written"], a.data["overwritten"] = res.Written, res.Overwrite
	return a.say("ouch.text.compress_done", res.Files, text)
}

func handleDecompress(ctx context.Context, call provider.Call) contract.Outcome {
	base, err := reading(call)
	if err != nil {
		return mapError(call, err)
	}
	if len(call.Args) < 2 {
		return mapError(call, usage("input", "give the folder and one archive or more"))
	}
	r := client.DecompressRequest{
		Reading: base, Folder: call.Args[0], Archives: call.Args[1:], Force: on(call, "force"), DryRun: on(call, "dry-run"),
		Confirm: func(path string) error {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return declined{denied}
			}
			return nil
		},
	}
	res, err := newClient().Decompress(ctx, call, r)
	if err != nil {
		return mapError(call, err)
	}
	a := answer{call, fields{
		"folder": r.Folder, "formats": res.Formats, "items": res.Items, "bytes": res.Bytes, "creates_folder": res.Creates, "replaced": res.Replaced,
	}}.totals(res.Totals)
	text := fields{"Folder": provider.Display(r.Folder), "Size": call.Printer.Size(res.Bytes)}
	if r.DryRun {
		a.data["dry_run"], a.data["overwrite"] = true, res.Replaced > 0
		a.data["pending_checks"] = provider.PendingWrite(call.Printer, res.Replaced > 0)
		return a.say("ouch.text.decompress_plan", res.Files, text)
	}
	return a.say("ouch.text.decompress_done", res.Files, text)
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := reading(call)
	if err != nil {
		return mapError(call, err)
	}
	res, err := newClient().List(ctx, call, call.Args, r)
	if err != nil {
		return mapError(call, err)
	}
	for _, e := range res.Entries {
		id := "ouch.text.entry"
		if e.Target != "" {
			id = "ouch.text.entry_link"
		}
		provider.PrintLine(call, call.Printer.T(id, fields{"Name": e.Name, "Target": e.Target}))
	}
	a := answer{call, fields{"entries": res.Entries, "formats": res.Formats, "count": len(res.Entries)}}.totals(res.Totals)
	return a.say("ouch.text.list_done", len(res.Entries), nil)
}

func handleTree(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := reading(call)
	if err != nil {
		return mapError(call, err)
	}
	if len(call.Args) != 1 {
		return mapError(call, usage("input", "give one archive"))
	}
	res, err := newClient().Draw(ctx, call, call.Args[0], r)
	if err != nil {
		return mapError(call, err)
	}
	a := answer{call, fields{"archive": call.Args[0], "format": res.Format, "tree": res.Text, "lines": res.Lines, "depth": res.Depth}}
	return a.say("ouch.text.tree", res.Lines, fields{"Tree": res.Text})
}
