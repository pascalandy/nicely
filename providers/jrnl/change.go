package jrnl

import (
	"context"
	"errors"

	"github.com/pascalandy/nicely/providers/jrnl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// confirmed runs a write, and runs it once more when the user allows the overwrite in a terminal.
func confirmed[T any](ctx context.Context, call provider.Call, write func(client.WriteRequest) (T, error)) (T, *contract.Outcome) {
	w := client.WriteRequest{Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true"}
	result, err := write(w)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !w.DryRun && !w.Force {
		allowed, denied := provider.ConfirmOverwrite(ctx, call, overwrite.Path)
		if !allowed {
			return result, &denied
		}
		w.Force = true
		result, err = write(w)
	}
	if err != nil {
		out := mapError(call, err)
		return result, &out
	}
	return result, nil
}

// finish adds the keys that a plan or a write needs.
func finish(call provider.Call, data fields, overwrite bool, size int64) contract.Outcome {
	if call.Flags["dry-run"] == "true" {
		data["dry_run"], data["overwrite"] = true, overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, overwrite)
		provider.PrintLine(call, call.Printer.T("jrnl.text.planned"))
	} else {
		data["bytes_written"] = size
	}
	return contract.Outcome{Data: data}
}

func handleAdd(ctx context.Context, call provider.Call) contract.Outcome {
	from := source(call)
	text := client.Text{Body: argAt(call.Args, 0), Date: call.Flags["date"], Starred: call.Flags["starred"] == "true"}
	result, refused := confirmed(ctx, call, func(w client.WriteRequest) (client.Changed, error) {
		return tool.Add(ctx, call, from, text, w)
	})
	if refused != nil {
		return *refused
	}
	printEntry(call, result.Entry)
	provider.PrintLine(call, call.Printer.T("jrnl.text.added", fields{"Path": provider.Display(result.Path), "Total": result.Total}))
	return finish(call, fields{
		"journal": from.Journal, "path": result.Path, "created": result.Created, "entry": result.Entry, "entry_count": result.Total,
	}, !result.Created, result.Bytes)
}

func handleImport(ctx context.Context, call provider.Call) contract.Outcome {
	from, input := source(call), argAt(call.Args, 0)
	result, refused := confirmed(ctx, call, func(w client.WriteRequest) (client.Changed, error) {
		return tool.Import(ctx, call, from, input, w)
	})
	if refused != nil {
		return *refused
	}
	provider.PrintLine(call, call.Printer.T("jrnl.text.imported", fields{
		"Path": provider.Display(result.Path), "Added": result.Added, "Skipped": result.Skipped, "Removed": result.Duplicates,
	}))
	return finish(call, fields{
		"journal": from.Journal, "path": result.Path, "input": input, "created": result.Created, "imported_count": result.Added,
		"skipped_count": result.Skipped, "removed_duplicate_count": result.Duplicates, "entry_count": result.Total,
	}, !result.Created, result.Bytes)
}

func export(call provider.Call, standard string) client.Export {
	e := client.Export{From: source(call), Filter: filter(call), Format: call.Flags["format"], Output: argAt(call.Args, 0)}
	if e.Format == "" {
		e.Format = standard
	}
	return e
}

func handleExport(ctx context.Context, call provider.Call) contract.Outcome {
	e := export(call, "markdown")
	result, refused := confirmed(ctx, call, func(w client.WriteRequest) (client.Exported, error) {
		return tool.Export(ctx, call, e, w)
	})
	if refused != nil {
		return *refused
	}
	provider.PrintLine(call, call.Printer.T("jrnl.text.exported", fields{"Path": provider.Display(e.Output), "Number": result.Entries}))
	return finish(call, fields{
		"journal": e.From.Journal, "output": e.Output, "format": e.Format, "entry_count": result.Entries,
	}, result.Overwrite, result.Bytes)
}

func handleSplit(ctx context.Context, call provider.Call) contract.Outcome {
	e := export(call, "yaml")
	result, refused := confirmed(ctx, call, func(w client.WriteRequest) (client.Exported, error) {
		return tool.Split(ctx, call, e, w)
	})
	if refused != nil {
		if len(result.Files) > 0 {
			refused.Data = fields{"output": e.Output, "files": result.Files}
		}
		return *refused
	}
	for _, file := range result.Files {
		provider.PrintLine(call, provider.Display(file))
	}
	provider.PrintLine(call, call.Printer.T("jrnl.text.split", fields{"Path": provider.Display(e.Output), "Number": len(result.Files)}))
	return finish(call, fields{
		"journal": e.From.Journal, "output": e.Output, "format": e.Format, "entry_count": result.Entries,
		"file_count": len(result.Files), "files": result.Files,
	}, result.Overwrite, result.Bytes)
}
