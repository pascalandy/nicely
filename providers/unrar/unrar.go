// Package unrar lists, tests, and extracts local RAR archives with unrar through Nicely.
package unrar

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/unrar/client"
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

// Provider registers the unrar commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"unrar extract": with(extract),
		"unrar entry":   with(entry),
		"unrar list":    with(list),
		"unrar test":    with(test),
	},
}

type fields = map[string]any

// answer is the data of a success, and the words of its line for a human. Count chooses the plural form.
// Its message has the ID unrar.text.<verb>, or unrar.text.<verb>_plan for a dry run.
type answer struct {
	data, words fields
	count       int
}

// request is one validated call. force starts as --force, and becomes true after a yes in the terminal.
type request struct {
	provider.Call
	client *client.Client
	force  bool
}

func (r request) on(flag string) bool { return r.Flags[flag] == "true" }

func with(handle func(request) (answer, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		c, err := client.New(ctx, call, manifest)
		if err != nil {
			return failed(call, err)
		}
		r := request{Call: call, client: c, force: call.Flags["force"] == "true"}
		a, err := handle(r)
		var occupied *client.Error
		if errors.As(err, &occupied) && occupied.Code == contract.ConfirmationRequired && !r.on("dry-run") && !r.force {
			yes, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
			if !yes {
				return denied
			}
			r.force = true
			a, err = handle(r)
		}
		if err != nil {
			return failed(call, err)
		}
		id := "unrar.text." + strings.TrimPrefix(call.Path, "unrar ")
		if r.on("dry-run") {
			id += "_plan"
			a.data["dry_run"] = true
		}
		provider.PrintLine(call, call.Printer.N(id, a.count, a.words))
		return contract.Outcome{Data: a.data}
	}
}

func failed(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var own *client.Error
	if !errors.As(err, &own) || own.Code == contract.Runtime {
		return provider.Fail(call, contract.Runtime, "unrar.error.runtime", "unrar.hint.runtime", nil)
	}
	data := fields{"Path": provider.Display(own.Path)}
	switch own.Code {
	case contract.ConfirmationRequired:
		return provider.Fail(call, own.Code, "confirm.required", "confirm.hint", data)
	case contract.UsageInvalid:
		return provider.Fail(call, own.Code, "unrar.error.usage", "unrar.hint."+own.Hint, fields{"Value": provider.Display(i18n.Clip(own.Path))})
	}
	id := strings.ToLower(strings.TrimPrefix(string(own.Code), "UNRAR_"))
	return provider.Fail(call, own.Code, "unrar.error."+id, "unrar.hint."+id, data)
}

// size reads a flag in bytes. It is -1 without the flag, and -2 for a value that is no size.
func (r request) size(flag string) int64 {
	raw, given := r.Flags[flag]
	if !given {
		return -1
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return -2
	}
	return n
}

func extract(r request) (answer, error) {
	req := client.ExtractRequest{
		Archive: r.Args[0], Folder: r.Args[1], Entries: append([]string(nil), r.Lists["entry"]...), Exclude: r.Lists["exclude"],
		SmallerThan: r.size("smaller-than"), LargerThan: r.size("larger-than"), After: r.Flags["after"], Before: r.Flags["before"],
		Flat: r.on("flat"), Strip: r.Flags["strip"], Lowercase: r.on("lowercase"), Uppercase: r.on("uppercase"),
		SkipLinks: r.on("skip-links"), Versions: r.on("versions"), KeepBroken: r.on("keep-broken"),
		Existing: r.Flags["existing"], Force: r.force, DryRun: r.on("dry-run"),
	}
	for _, flag := range []string{"smaller-than", "larger-than"} {
		if r.size(flag) == -2 {
			return answer{}, &client.Error{Code: contract.UsageInvalid, Hint: "size", Path: r.Flags[flag]}
		}
	}
	done, err := r.client.Extract(req)
	if err != nil {
		return answer{}, err
	}
	data := fields{
		"archive": req.Archive, "folder": req.Folder, "format": done.Format, "flat": req.Flat, "creates_folder": done.Creates,
		"files": done.Files, "folders": done.Folders, "links": done.Links, "total_bytes": done.Bytes,
		"replaced": done.Replaced, "skipped": done.Skipped, "broken_files": done.Broken,
	}
	if req.DryRun {
		data["overwrite"] = done.Replaced > 0
		data["pending_checks"] = provider.PendingWrite(r.Printer, done.Replaced > 0)
	}
	words := fields{"Folder": provider.Display(req.Folder), "Size": r.Printer.Size(done.Bytes), "Replaced": done.Replaced, "Skipped": done.Skipped, "Broken": done.Broken}
	return answer{data, words, done.Files}, nil
}

func entry(r request) (answer, error) {
	req := client.EntryRequest{Archive: r.Args[0], Name: r.Args[1], Path: r.Args[2], Force: r.force, DryRun: r.on("dry-run")}
	done, err := r.client.Entry(req)
	if err != nil {
		return answer{}, err
	}
	data := fields{"archive": req.Archive, "entry": done.Entry.Path, "output": req.Path, "format": done.Format, "encrypted": done.Entry.Encrypted}
	size := done.Bytes
	if req.DryRun {
		size = done.Entry.Size
		data["overwrite"], data["expected_bytes"] = done.Overwrite, size
		data["pending_checks"] = provider.PendingWrite(r.Printer, done.Overwrite)
	} else {
		data["bytes_written"], data["overwritten"] = size, done.Overwrite
	}
	return answer{data, fields{"Entry": provider.Display(done.Entry.Path), "Output": provider.Display(req.Path), "Size": r.Printer.Size(size)}, 1}, nil
}

func counted(archive string, l client.Listing) (fields, client.Counts) {
	n := l.Counts()
	return fields{
		"archive": archive, "format": l.Format, "files": n.Files, "folders": n.Folders, "links": n.Links,
		"old_versions": n.Versions, "total_bytes": n.Bytes, "encrypted": n.Encrypted, "volume_count": len(l.Volumes),
	}, n
}

func list(r request) (answer, error) {
	l, err := r.client.List(r.Args[0])
	if err != nil {
		return answer{}, err
	}
	data, n := counted(r.Args[0], l)
	data["entries"], data["entry_count"], data["packed_bytes"] = l.Entries, len(l.Entries), n.Packed
	data["solid"], data["locked"], data["names_encrypted"] = l.Solid, l.Locked, l.NamesEncrypted
	data["comment"], data["has_comment"] = l.Comment, l.Comment != ""
	if l.Comment != "" {
		provider.PrintLine(r.Call, r.Printer.T("unrar.text.comment", fields{"Comment": provider.Display(l.Comment)}))
	}
	for _, e := range l.Entries {
		id := "unrar.text.entry_row"
		if e.Target != "" {
			id = "unrar.text.entry_link"
		}
		provider.PrintLine(r.Call, r.Printer.T(id, fields{
			"Name": provider.Display(e.Path), "Target": provider.Display(e.Target), "Size": r.Printer.Size(e.Size), "Time": e.Modified,
		}))
	}
	return answer{data, fields{"Size": r.Printer.Size(n.Bytes)}, len(l.Entries)}, nil
}

func test(r request) (answer, error) {
	l, err := r.client.Test(r.Args[0])
	if err != nil {
		return answer{}, err
	}
	data, n := counted(r.Args[0], l)
	data["valid"] = true
	return answer{data, fields{"Archive": provider.Display(r.Args[0]), "Size": r.Printer.Size(n.Bytes)}, n.Files}, nil
}
