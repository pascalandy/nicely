package rsync

import (
	"context"

	"github.com/pascalandy/nicely/providers/rsync/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func transferPending(call provider.Call) []provider.PendingCheck {
	return []provider.PendingCheck{{ID: "sync.transfer", Message: call.Printer.T("rsync.pending.sync")}}
}

// printChanges lists the changes up to the limit, and returns the listed ones.
func printChanges(call provider.Call, changes []client.Change) []client.Change {
	shown := changes[:min(len(changes), client.ItemLimit)]
	for _, c := range shown {
		provider.PrintLine(call, call.Printer.T("rsync.text.change", fields{"Path": provider.Display(c.Path), "Change": c.Change}))
	}
	return shown
}

func handleSync(ctx context.Context, call provider.Call) contract.Outcome {
	source, destination := call.Args[0], call.Args[1]
	var res client.Synced
	dryRun := set(call, "dry-run")
	if refused := confirmed(ctx, call, destination, func(force bool) (err error) {
		res, err = newClient().Sync(ctx, call, source, destination, client.Transfer{
			Exclude: call.Lists["exclude"], Checksum: set(call, "checksum"), Force: force, DryRun: dryRun,
		})
		return err
	}); refused != nil {
		if n := len(refused.Errors); n == 1 && refused.Errors[0].Code == contract.ConfirmationRequired && call.Mode != contract.Interactive {
			return provider.Fail(call, contract.ConfirmationRequired, "rsync.error.sync_confirm", "rsync.hint.sync_confirm", fields{"Path": provider.Display(destination)})
		}
		return *refused
	}
	data := fields{
		"source": source, "destination": destination, "created": res.Created, "updated": res.Updated,
		"skipped": res.Skipped, "bytes": res.Bytes,
	}
	text := "rsync.text.sync_done"
	if dryRun {
		text = "rsync.text.sync_dry_run"
		shown := printChanges(call, res.Changes)
		data["dry_run"] = true
		data["overwrite"] = res.Updated > 0
		data["changes"], data["truncated"] = shown, len(res.Changes) > len(shown)
		data["pending_checks"] = transferPending(call)
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Source": provider.Display(source), "Destination": provider.Display(destination),
		"Created": res.Created, "Updated": res.Updated, "Skipped": res.Skipped,
	}))
	return contract.Outcome{Data: data}
}

func handleSnapshot(ctx context.Context, call provider.Call) contract.Outcome {
	source, previous, output := call.Args[0], call.Args[1], call.Args[2]
	dryRun := set(call, "dry-run")
	res, err := newClient().Snapshot(ctx, call, source, previous, output, client.Transfer{Exclude: call.Lists["exclude"], DryRun: dryRun})
	if err != nil {
		return mapError(call, err)
	}
	data := fields{
		"source": source, "previous": previous, "output": output,
		"linked": res.Linked, "copied": res.Copied, "skipped": res.Skipped, "bytes": res.Bytes,
	}
	text := "rsync.text.snapshot_done"
	if dryRun {
		text = "rsync.text.snapshot_dry_run"
		data["dry_run"], data["overwrite"] = true, false
		data["pending_checks"] = transferPending(call)
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(output), "Linked": res.Linked, "Copied": res.Copied,
		"Size": call.Printer.Size(res.Bytes), "Skipped": res.Skipped,
	}))
	return contract.Outcome{Data: data}
}
