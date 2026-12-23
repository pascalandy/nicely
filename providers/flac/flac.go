// Package flac provides bounded local FLAC audio commands through Nicely.
package flac

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/flac/client"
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

// Provider registers the flac commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"flac encode":  handleEncode,
		"flac decode":  handleDecode,
		"flac test":    handleTest,
		"flac analyze": handleAnalyze,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var notFound *client.FileNotFoundError
	if errors.As(err, &notFound) {
		return provider.Fail(call, client.CodeFileNotFound, "flac.error.file_not_found", "flac.hint.file_not_found", fields{"Path": provider.Display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return provider.Fail(call, client.CodePermissionDenied, "flac.error.permission_denied", "flac.hint.permission_denied", fields{"Path": provider.Display(perm.Path)})
	}
	var invalid *client.InvalidAudioError
	if errors.As(err, &invalid) {
		return provider.Fail(call, client.CodeInvalidAudio, "flac.error.invalid_audio", "flac.hint.invalid_audio", fields{"Path": provider.Display(invalid.Path)})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, client.CodeOutputConflict, "flac.error.output_conflict", "flac.hint.output_conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "flac.hint.input"
		if usage.HintKey != "" {
			hint = "flac.hint." + usage.HintKey
		}
		if usage.MsgKey != "" {
			return provider.Fail(call, contract.UsageInvalid, "flac.error."+usage.MsgKey, hint, nil)
		}
		return provider.Fail(call, contract.UsageInvalid, "flac.error.usage", hint, fields{"Detail": i18n.OutsideError(usage.Outside)})
	}
	return provider.Fail(call, contract.Runtime, "flac.error.runtime", "flac.hint.runtime", nil)
}

func parseLevel(call provider.Call) (int, error) {
	raw, ok := call.Flags["level"]
	if !ok || raw == "" {
		return 5, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 8 {
		return 0, &client.UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "invalid --level value"}
	}
	return n, nil
}

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}

func handleEncode(ctx context.Context, call provider.Call) contract.Outcome {
	level, err := parseLevel(call)
	if err != nil {
		return mapError(call, err)
	}
	dryRun := call.Flags["dry-run"] == "true"
	req := client.EncodeRequest{
		Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Level: level, Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Encode(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Encode(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("flac.text.encode_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": res.Input, "output": res.Output,
			"overwrite": res.Overwrite, "level": res.Level,
			"pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("flac.text.encode_done", fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "output": res.Output, "bytes_written": res.BytesWritten, "level": res.Level,
	}}
}

func handleDecode(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.DecodeRequest{
		Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Decode(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Decode(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("flac.text.decode_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": res.Input, "output": res.Output,
			"overwrite": res.Overwrite, "pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("flac.text.decode_done", fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "output": res.Output, "bytes_written": res.BytesWritten,
	}}
}

func handleTest(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Test(ctx, call, argAt(call.Args, 0))
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("flac.text.test_ok", fields{"Input": provider.Display(res.Input)}))
	return contract.Outcome{Data: fields{"input": res.Input, "valid": res.Valid}}
}

func handleAnalyze(ctx context.Context, call provider.Call) contract.Outcome {
	dryRun := call.Flags["dry-run"] == "true"
	req := client.AnalyzeRequest{
		Input: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Force: call.Flags["force"] == "true", DryRun: dryRun,
	}
	c := newClient()
	res, err := c.Analyze(ctx, call, req)
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) && !dryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = c.Analyze(ctx, call, req)
	}
	if err != nil {
		return mapError(call, err)
	}
	if dryRun {
		provider.PrintLine(call, call.Printer.T("flac.text.analyze_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		return contract.Outcome{Data: fields{
			"dry_run": true, "input": res.Input, "output": res.Output,
			"overwrite": res.Overwrite, "pending_checks": provider.PendingWrite(call.Printer, res.Overwrite),
		}}
	}
	provider.PrintLine(call, call.Printer.T("flac.text.analyze_done", fields{
		"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.BytesWritten),
	}))
	return contract.Outcome{Data: fields{
		"input": res.Input, "output": res.Output, "bytes_written": res.BytesWritten,
	}}
}
