// Package rsync provides local file and folder jobs of rsync through Nicely.
package rsync

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/rsync/client"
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

// Provider registers the rsync commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"rsync copy":         handleCopy,
		"rsync list":         handleList,
		"rsync compare":      handleCompare,
		"rsync sync":         handleSync,
		"rsync snapshot":     handleSnapshot,
		"rsync batch create": handleBatchCreate,
		"rsync batch apply":  handleBatchApply,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

var texts = map[contract.Code][2]string{
	client.CodeFileNotFound:        {"rsync.error.file_not_found", "rsync.hint.file_not_found"},
	client.CodePermissionDenied:    {"rsync.error.permission_denied", "rsync.hint.permission_denied"},
	client.CodeEmptyInput:          {"rsync.error.empty_input", "rsync.hint.empty_input"},
	client.CodeInvalidBatch:        {"rsync.error.invalid_batch", "rsync.hint.invalid_batch"},
	client.CodeBatchMismatch:       {"rsync.error.batch_mismatch", "rsync.hint.batch_mismatch"},
	client.CodeDestinationConflict: {"rsync.error.destination_conflict", "rsync.hint.destination_conflict"},
	client.CodeOutputConflict:      {"rsync.error.output_conflict", "rsync.hint.output_conflict"},
	client.CodeOutputExists:        {"rsync.error.output_exists", "rsync.hint.output_exists"},
	client.CodeSyncIncomplete:      {"rsync.error.sync_incomplete", "rsync.hint.sync_incomplete"},
	contract.ConfirmationRequired:  {"confirm.required", "confirm.hint"},
}

func mapError(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var known *client.Error
	if errors.As(err, &known) {
		if known.Code == client.CodeSyncIncomplete && known.Detail != "" {
			return provider.Fail(call, known.Code, "rsync.error.sync_stopped", "rsync.hint.sync_incomplete", fields{
				"Path": provider.Display(known.Path), "Detail": strconv.QuoteToGraphic(known.Detail),
			})
		}
		if text, ok := texts[known.Code]; ok {
			return provider.Fail(call, known.Code, text[0], text[1], fields{"Path": provider.Display(known.Path)})
		}
		if known.Code == contract.UsageInvalid {
			return provider.Fail(call, known.Code, "rsync.error.usage", "rsync.hint."+known.Hint, fields{"Detail": i18n.Clip(known.Detail)})
		}
	}
	return provider.Fail(call, contract.Runtime, "rsync.error.runtime", "rsync.hint.runtime", nil)
}

func set(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

// confirmed repeats run with the permission to replace after a yes in the terminal.
func confirmed(ctx context.Context, call provider.Call, path string, run func(force bool) error) *contract.Outcome {
	force := set(call, "force")
	err := run(force)
	var known *client.Error
	if errors.As(err, &known) && known.Code == contract.ConfirmationRequired && !force && !set(call, "dry-run") {
		yes, denied := provider.ConfirmOverwrite(ctx, call, path)
		if !yes {
			return &denied
		}
		err = run(true)
	}
	if err != nil {
		out := mapError(call, err)
		return &out
	}
	return nil
}

type writer func(c client.Client, w client.Write) (client.Written, error)

// write runs a command that publishes one file. Data holds the inputs of the answer.
func write(ctx context.Context, call provider.Call, output string, data fields, run writer) contract.Outcome {
	var res client.Written
	dryRun := set(call, "dry-run")
	if refused := confirmed(ctx, call, output, func(force bool) (err error) {
		res, err = run(newClient(), client.Write{Output: output, Force: force, DryRun: dryRun})
		return err
	}); refused != nil {
		return *refused
	}
	data["output"] = output
	if _, ok := data["new"]; ok {
		data["skipped"] = res.Skipped
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("rsync.text.write_dry_run", fields{"Output": provider.Display(output)}))
		data["dry_run"] = true
		data["overwrite"] = res.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		if _, ok := data["batch"]; ok && res.Folder {
			data["pending_checks"] = transferPending(call)
		}
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("rsync.text.write_done", fields{
		"Output": provider.Display(output), "Size": call.Printer.Size(res.Bytes),
	}))
	data["bytes_written"] = res.Bytes
	return contract.Outcome{Data: data}
}

func handleCopy(ctx context.Context, call provider.Call) contract.Outcome {
	source := call.Args[0]
	return write(ctx, call, call.Args[1], fields{"source": source}, func(c client.Client, w client.Write) (client.Written, error) {
		return c.Copy(ctx, call, source, w)
	})
}

func handleBatchCreate(ctx context.Context, call provider.Call) contract.Outcome {
	updated, old := call.Args[0], call.Args[1]
	return write(ctx, call, call.Args[2], fields{"new": updated, "old": old}, func(c client.Client, w client.Write) (client.Written, error) {
		return c.BatchCreate(ctx, call, updated, old, w)
	})
}

func handleBatchApply(ctx context.Context, call provider.Call) contract.Outcome {
	batch, old := call.Args[0], call.Args[1]
	out := write(ctx, call, call.Args[2], fields{"batch": batch, "old": old}, func(c client.Client, w client.Write) (client.Written, error) {
		return c.BatchApply(ctx, call, batch, old, w)
	})
	if data, ok := out.Data.(fields); ok && data["dry_run"] == true {
		pending, _ := data["pending_checks"].([]provider.PendingCheck)
		data["pending_checks"] = append(pending, provider.PendingCheck{ID: "batch.verify", Message: call.Printer.T("rsync.pending.batch")})
	}
	return out
}
