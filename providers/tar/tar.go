// Package tar provides bounded commands for local plain tar archives.
package tar

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/tar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the tar commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"tar create": writes("created", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			format := call.Flags["format"]
			if format == "" {
				format = "gnu"
			}
			t.Output = call.Args[0]
			return tool.Create(ctx, call, client.CreateRequest{Target: t, Paths: call.Args[1:], Excludes: call.Lists["exclude"], Format: format})
		}),
		"tar append": writes("appended", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			return tool.Append(ctx, call, change(call, t))
		}),
		"tar update": writes("updated", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			return tool.Update(ctx, call, change(call, t))
		}),
		"tar delete": writes("deleted", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			return tool.Delete(ctx, call, change(call, t))
		}),
		"tar concatenate": writes("concatenated", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			t.Output = call.Args[2]
			return tool.Concatenate(ctx, call, client.ChangeRequest{Target: t, Archive: call.Args[0]}, call.Args[1])
		}),
		"tar extract-file": writes("extracted_file", func(ctx context.Context, call provider.Call, t client.Target) (client.Written, error) {
			t.Output = call.Args[2]
			return tool.ExtractFile(ctx, call, call.Args[0], call.Args[1], t)
		}),
		"tar extract": extract,
		"tar list":    list,
		"tar compare": compare,
	},
}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

// change reads the arguments <archive> <output> <names>.
func change(call provider.Call, t client.Target) client.ChangeRequest {
	t.Output = call.Args[1]
	return client.ChangeRequest{Target: t, Archive: call.Args[0], Names: call.Args[2:]}
}

func fail(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var refused *client.SubjectError
	if errors.As(err, &refused) {
		data := fields{"Subject": provider.Display(refused.Subject), "Path": provider.Display(refused.Subject)}
		if refused.Reason == client.OverwriteRequired {
			return provider.Fail(call, refused.Code(), "confirm.required", "confirm.hint", data)
		}
		return provider.Fail(call, refused.Code(), "tar.error."+string(refused.Reason), "tar.hint."+string(refused.Reason), data)
	}
	return provider.Fail(call, contract.Runtime, "tar.error.runtime", "tar.hint.runtime", nil)
}

type writer func(context.Context, provider.Call, client.Target) (client.Written, error)

// writes runs a command that writes one file. text names its line for a human.
func writes(text string, write writer) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		target := client.Target{Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true"}
		result, err := write(ctx, call, target)
		var refused *client.SubjectError
		if errors.As(err, &refused) && refused.Reason == client.OverwriteRequired && !target.DryRun {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, refused.Subject)
			if !confirmed {
				return denied
			}
			target.Force = true
			result, err = write(ctx, call, target)
		}
		if err != nil {
			return fail(call, err)
		}
		output := provider.Display(result.Output)
		if target.DryRun {
			provider.PrintLine(call, call.Printer.T("tar.text.planned", fields{"Output": output}))
			return contract.Outcome{Data: fields{
				"dry_run": true, "output": result.Output, "overwrite": result.Overwrite,
				"pending_checks": provider.PendingWrite(call.Printer, result.Overwrite),
			}}
		}
		provider.PrintLine(call, call.Printer.T("tar.text."+text, fields{
			"Output": output, "Size": call.Printer.Size(result.BytesWritten), "Entries": result.Entries, "Changed": result.Changed,
		}))
		data := fields{"output": result.Output, "bytes_written": result.BytesWritten}
		if text != "extracted_file" {
			data["entries"] = result.Entries
			data["entries_changed"] = result.Changed
		}
		return contract.Outcome{Data: data}
	}
}

func extract(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	result, err := tool.Extract(ctx, call, call.Args[0], call.Args[1], dryRun)
	if err != nil {
		return fail(call, err)
	}
	data := fields{
		"directory": result.Folder, "creates_directory": result.Creates,
		"entries": result.Entries, "bytes_written": result.Bytes,
	}
	text := "tar.text.extracted"
	if dryRun {
		text = "tar.text.extract_planned"
		delete(data, "bytes_written")
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(call.Printer, false)
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Folder": provider.Display(result.Folder), "Entries": result.Entries, "Size": call.Printer.Size(result.Bytes),
	}))
	return contract.Outcome{Data: data}
}

func list(ctx context.Context, call provider.Call) contract.Outcome {
	entries, err := tool.List(ctx, call, call.Args[0])
	if err != nil {
		return fail(call, err)
	}
	members, total := make([]fields, len(entries)), int64(0)
	for i, entry := range entries {
		total += entry.Size
		members[i] = fields{
			"name": entry.Name, "type": string(entry.Kind), "size": entry.Size,
			"mode": entry.Mode, "modified": entry.Modified.Format("2006-01-02T15:04:05.999999999Z07:00"),
		}
		if entry.Target != "" {
			members[i]["target"] = entry.Target
		}
		provider.PrintLine(call, call.Printer.T("tar.text.member", fields{
			"Name": provider.Display(entry.Name), "Kind": string(entry.Kind), "Size": call.Printer.Size(entry.Size),
		}))
	}
	provider.PrintLine(call, call.Printer.T("tar.text.listed", fields{"Entries": len(entries), "Size": call.Printer.Size(total)}))
	return contract.Outcome{Data: fields{
		"archive": call.Args[0], "entries": len(entries), "content_bytes": total, "members": members,
	}}
}

func compare(ctx context.Context, call provider.Call) contract.Outcome {
	result, err := tool.Compare(ctx, call, call.Args[0], call.Args[1])
	if err != nil {
		return fail(call, err)
	}
	found := make([]fields, len(result.Differences))
	for i, difference := range result.Differences {
		found[i] = fields{"name": difference.Name, "kind": difference.Kind}
		provider.PrintLine(call, call.Printer.T("tar.text.difference", fields{"Name": provider.Display(difference.Name), "Kind": difference.Kind}))
	}
	summary := "tar.text.identical"
	switch {
	case !result.SameContent:
		summary = "tar.text.different"
	case len(found) > 0:
		summary = "tar.text.same_content"
	}
	provider.PrintLine(call, call.Printer.T(summary, fields{"Total": len(found)}))
	return contract.Outcome{Data: fields{
		"archive": call.Args[0], "directory": call.Args[1], "identical": len(found) == 0,
		"same_content": result.SameContent, "difference_count": len(found), "differences": found,
	}}
}
