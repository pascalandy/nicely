package rsync

import (
	"context"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	path := call.Args[0]
	res, err := newClient().List(ctx, call, path, call.Lists["exclude"])
	if err != nil {
		return mapError(call, err)
	}
	total := len(res.Entries)
	shown := res.Entries[:min(total, client.ItemLimit)]
	for _, e := range shown {
		provider.PrintLine(call, call.Printer.T("rsync.text.list_entry", fields{
			"Path": provider.Display(e.Path), "Type": e.Type, "Size": call.Printer.Size(e.Size),
		}))
	}
	provider.PrintLine(call, call.Printer.T("rsync.text.list_total", fields{
		"Entries": total, "Shown": len(shown), "Size": call.Printer.Size(res.Bytes),
	}))
	return contract.Outcome{Data: fields{
		"path": path, "total": total, "files": res.Files, "folders": res.Folders, "links": res.Links,
		"others": res.Others, "total_bytes": res.Bytes, "truncated": total > len(shown), "entries": shown,
	}}
}

func handleCompare(ctx context.Context, call provider.Call) contract.Outcome {
	source, destination := call.Args[0], call.Args[1]
	res, err := newClient().Compare(ctx, call, source, destination, call.Lists["exclude"])
	if err != nil {
		return mapError(call, err)
	}
	total := len(res.Changes)
	shown := printChanges(call, res.Changes)
	provider.PrintLine(call, call.Printer.T("rsync.text.compare_total", fields{
		"Missing": res.Missing, "Changed": res.Changed, "Extraneous": res.Extraneous, "Skipped": res.Skipped,
	}))
	return contract.Outcome{Data: fields{
		"source": source, "destination": destination, "in_sync": total == 0 && res.Skipped == 0,
		"missing": res.Missing, "changed": res.Changed, "extraneous": res.Extraneous, "skipped": res.Skipped,
		"truncated": total > len(shown), "changes": shown,
	}}
}
