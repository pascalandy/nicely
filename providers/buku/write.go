package buku

import (
	"context"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// planned marks the answer of a dry run.
func planned(call provider.Call, data fields, checks []provider.PendingCheck) {
	if on(call, "dry-run") {
		data["dry_run"], data["pending_checks"] = true, checks
		provider.PrintLine(call, call.Printer.T("buku.text.plan"))
	}
}

func pending(call provider.Call) []provider.PendingCheck {
	return []provider.PendingCheck{{ID: "buku.write", Message: call.Printer.T("buku.pending.write")}}
}

// changed answers with the records that a write touched.
func changed(call provider.Call, result client.Change, touched []client.Bookmark, more fields) contract.Outcome {
	data := fields{"database": result.Database, "count": len(touched), "total": result.Total, "bookmarks": touched}
	for key, value := range more {
		data[key] = value
	}
	planned(call, data, pending(call))
	show(call, touched)
	provider.PrintLine(call, call.Printer.T("buku.text.changed", fields{"Number": len(touched), "Total": result.Total, "Path": provider.Display(result.Database)}))
	return contract.Outcome{Data: data}
}

func handleAdd(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := agreed(ctx, call, func(w client.Write) (client.Change, error) {
		return tool.Add(ctx, call, w, client.Bookmark{URL: call.Args[0], Title: call.Flags["title"], Note: call.Flags["note"], Tags: call.Lists["tag"]})
	})
	if refused != nil {
		return *refused
	}
	return changed(call, result, result.Bookmarks, fields{"created": result.Created})
}

func handleUpdate(ctx context.Context, call provider.Call) contract.Outcome {
	edit := client.Edit{Tags: call.Lists["tag"], AddTags: call.Lists["add-tag"], Without: call.Lists["remove-tag"]}
	if text, given := call.Flags["url"]; given {
		edit.URL = &text
	}
	if text, given := call.Flags["title"]; given {
		edit.Title = &text
	}
	if text, given := call.Flags["note"]; given {
		edit.Note = &text
	}
	result, refused := agreed(ctx, call, func(w client.Write) (client.Change, error) {
		if on(call, "clear-tags") {
			return tool.ClearTags(ctx, call, w, call.Args, edit)
		}
		return tool.Update(ctx, call, w, call.Args, edit)
	})
	if refused != nil {
		return *refused
	}
	return changed(call, result, result.Bookmarks, nil)
}

func handleRemove(ctx context.Context, call provider.Call) contract.Outcome {
	result, refused := agreed(ctx, call, func(w client.Write) (client.Change, error) {
		return tool.Remove(ctx, call, w, call.Args)
	})
	if refused != nil {
		return *refused
	}
	return changed(call, result, result.Removed, nil)
}

func handleRename(ctx context.Context, call provider.Call) contract.Outcome {
	merged := false
	result, refused := agreed(ctx, call, func(w client.Write) (result client.Change, err error) {
		result, merged, err = tool.Rename(ctx, call, w, call.Args[0], call.Args[1])
		return result, err
	})
	if refused != nil {
		return *refused
	}
	return changed(call, result, result.Bookmarks, fields{"merged": merged})
}

func handleImport(ctx context.Context, call provider.Call) contract.Outcome {
	input, kind, found := call.Args[0], "", 0
	result, refused := agreed(ctx, call, func(w client.Write) (result client.Change, err error) {
		result, kind, found, err = tool.Import(ctx, call, w, input, call.Flags["format"])
		return result, err
	})
	if refused != nil {
		return *refused
	}
	data := fields{
		"database": result.Database, "created": result.Created, "input": input, "format": kind, "found": found,
		"added": result.Added, "updated": len(result.Bookmarks) - result.Added, "total": result.Total,
	}
	planned(call, data, pending(call))
	provider.PrintLine(call, call.Printer.T("buku.text.imported", fields{"Path": provider.Display(input), "Found": found, "Added": result.Added, "Updated": len(result.Bookmarks) - result.Added}))
	return contract.Outcome{Data: data}
}

func handleExport(ctx context.Context, call provider.Call) contract.Outcome {
	output := call.Args[0]
	result, refused := agreed(ctx, call, func(w client.Write) (client.Exported, error) {
		return tool.Export(ctx, call, w, output, call.Flags["format"])
	})
	if refused != nil {
		return *refused
	}
	data := fields{
		"database": result.Database, "output": output, "format": result.Format, "count": result.Count,
		"altered": result.Altered, "lost_notes": result.LostNotes,
	}
	if on(call, "dry-run") {
		data["overwrite"] = result.Overwrite
	} else {
		data["bytes_written"] = result.Bytes
	}
	planned(call, data, provider.PendingWrite(call.Printer, result.Overwrite))
	provider.PrintLine(call, call.Printer.T("buku.text.exported", fields{"Number": result.Count, "Path": provider.Display(output)}))
	out := contract.Outcome{Data: data}
	if result.Altered+result.LostNotes > 0 {
		out.Warnings = []contract.Problem{{
			Code:    client.CodeExportChanged,
			Message: call.Printer.T("buku.warning.export_changed", fields{"Altered": result.Altered, "Notes": result.LostNotes, "Format": result.Format}),
			Hint:    call.Printer.T("buku.warning.export_changed_hint"),
		}}
	}
	return out
}
