// Package gzip provides bounded local gzip archive commands through Nicely.
package gzip

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/gzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the gzip commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"gzip compress":   handleCompress,
		"gzip decompress": handleDecompress,
		"gzip test":       handleTest,
		"gzip list":       handleList,
	},
}

type fields = map[string]any

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func newClient() client.Client { return client.Client{Manifest: manifest} }

func display(value string) string { return strconv.QuoteToGraphic(i18n.Clip(value)) }

func printLine(call provider.Call, line string) {
	if !call.JSON && call.Stdout != nil {
		_, _ = fmt.Fprintln(call.Stdout, line)
	}
}

func fail(call provider.Call, code contract.Code, msgKey, hintKey string, data fields) contract.Outcome {
	return contract.Outcome{
		Errors: []contract.Problem{{
			Code:    code,
			Message: call.Printer.T(msgKey, data),
			Hint:    call.Printer.T(hintKey, data),
		}},
	}
}

func confirmOverwrite(ctx context.Context, call provider.Call, path string) (bool, contract.Outcome) {
	if call.Mode != contract.Interactive {
		return false, fail(call, contract.ConfirmationRequired, "gzip.confirm.required", "gzip.confirm.hint", fields{"Path": display(path)})
	}
	p := call.Printer
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("gzip.confirm.overwrite", fields{"Path": display(path)}),
		Facts:    []tui.Fact{{Label: p.T("gzip.confirm.output"), Value: display(path)}},
		Choices:  p.T("gzip.confirm.choices"),
		Yes:      p.T("gzip.confirm.yes"),
	})
	if err != nil {
		return false, fail(call, contract.Runtime, "gzip.error.runtime", "gzip.hint.runtime", nil)
	}
	if !yes {
		return false, fail(call, contract.ConfirmationRequired, "gzip.confirm.declined", "gzip.confirm.hint", fields{"Path": display(path)})
	}
	return true, contract.Outcome{}
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var notFound *client.FileNotFoundError
	if errors.As(err, &notFound) {
		return fail(call, client.CodeFileNotFound, "gzip.error.file_not_found", "gzip.hint.file_not_found", fields{"Path": display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return fail(call, client.CodePermissionDenied, "gzip.error.permission_denied", "gzip.hint.permission_denied", fields{"Path": display(perm.Path)})
	}
	var invalid *client.InvalidArchiveError
	if errors.As(err, &invalid) {
		return fail(call, client.CodeInvalidArchive, "gzip.error.invalid_archive", "gzip.hint.invalid_archive", fields{"Path": display(invalid.Path)})
	}
	var empty *client.EmptyOutputError
	if errors.As(err, &empty) {
		return fail(call, client.CodeEmptyOutput, "gzip.error.empty_output", "gzip.hint.empty_output", fields{"Path": display(empty.Path)})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return fail(call, contract.ConfirmationRequired, "gzip.confirm.required", "gzip.confirm.hint", fields{"Path": display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return fail(call, client.CodeOutputConflict, "gzip.error.output_conflict", "gzip.hint.output_conflict", fields{"Path": display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "gzip.hint.input"
		if usage.HintKey != "" {
			hint = "gzip.hint." + usage.HintKey
		}
		return fail(call, contract.UsageInvalid, "gzip.error.usage", hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return fail(call, contract.Runtime, "gzip.error.runtime", "gzip.hint.runtime", nil)
}

func pendingForWrite(call provider.Call, overwrite bool) []pendingCheck {
	if overwrite {
		return []pendingCheck{{ID: "publication.rename", Message: call.Printer.T("gzip.pending.rename")}}
	}
	return []pendingCheck{{ID: "publication.link", Message: call.Printer.T("gzip.pending.link")}}
}

func parseLevel(call provider.Call) (int, error) {
	raw, ok := call.Flags["level"]
	if !ok || raw == "" {
		return 6, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 9 {
		return 0, &client.UsageError{HintKey: "level", Detail: "invalid --level value"}
	}
	return n, nil
}

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}

func handleCompress(ctx context.Context, call provider.Call) contract.Outcome {
	level, err := parseLevel(call)
	if err != nil {
		return mapError(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	req := client.CompressRequest{
		Input:     argAt(call.Args, 0),
		Output:    argAt(call.Args, 1),
		Level:     level,
		NoName:    call.Flags["no-name"] == "true",
		Rsyncable: call.Flags["rsyncable"] == "true",
		Force:     call.Flags["force"] == "true",
		DryRun:    dryRun,
	}
	c := newClient()
	res, err := c.Compress(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := confirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Compress(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		printLine(call, call.Printer.T("gzip.text.compress_dry_run", fields{"Input": display(res.Input), "Output": display(res.Output)}))
		return contract.Outcome{
			Data: fields{
				"dry_run":        true,
				"input":          res.Input,
				"output":         res.Output,
				"overwrite":      res.Overwrite,
				"level":          res.Level,
				"no_name":        res.NoName,
				"rsyncable":      res.Rsyncable,
				"pending_checks": pendingForWrite(call, res.Overwrite),
			},
		}
	}
	printLine(call, call.Printer.T("gzip.text.compress_done", fields{
		"Input":  display(res.Input),
		"Output": display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{
		Data: fields{
			"input":         res.Input,
			"output":        res.Output,
			"bytes_written": res.BytesWritten,
			"level":         res.Level,
			"no_name":       res.NoName,
			"rsyncable":     res.Rsyncable,
		},
	}
}

func handleDecompress(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.DecompressRequest{
		Input:  argAt(call.Args, 0),
		Output: argAt(call.Args, 1),
		Force:  call.Flags["force"] == "true",
		DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Decompress(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := confirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Decompress(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		printLine(call, call.Printer.T("gzip.text.decompress_dry_run", fields{"Input": display(res.Input), "Output": display(res.Output)}))
		return contract.Outcome{
			Data: fields{
				"dry_run":        true,
				"input":          res.Input,
				"output":         res.Output,
				"overwrite":      res.Overwrite,
				"pending_checks": pendingForWrite(call, res.Overwrite),
			},
		}
	}
	printLine(call, call.Printer.T("gzip.text.decompress_done", fields{
		"Input":  display(res.Input),
		"Output": display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{
		Data: fields{
			"input":         res.Input,
			"output":        res.Output,
			"bytes_written": res.BytesWritten,
		},
	}
}

func handleTest(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Test(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	printLine(call, call.Printer.T("gzip.text.test_ok", fields{"Input": display(res.Input)}))
	return contract.Outcome{Data: fields{"input": res.Input, "valid": res.Valid}}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().List(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	printLine(call, call.Printer.T("gzip.text.list_ok", fields{
		"Input":        display(res.Input),
		"Compressed":   call.Printer.Size(res.CompressedBytes),
		"Uncompressed": call.Printer.Size(res.UncompressedBytes),
		"Ratio":        fmt.Sprintf("%.1f%%", res.RatioPercent),
		"Name":         display(res.UncompressedName),
	}))
	return contract.Outcome{
		Data: fields{
			"input":              res.Input,
			"compressed_bytes":   res.CompressedBytes,
			"uncompressed_bytes": res.UncompressedBytes,
			"ratio_percent":      res.RatioPercent,
			"uncompressed_name":  res.UncompressedName,
		},
	}
}
