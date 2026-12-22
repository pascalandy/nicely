// Package zstd provides bounded local Zstandard commands through Nicely.
package zstd

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/zstd/client"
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

// Provider registers the zstd commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"zstd compress":   handleCompress,
		"zstd decompress": handleDecompress,
		"zstd test":       handleTest,
		"zstd list":       handleList,
		"zstd train":      handleTrain,
		"zstd benchmark":  handleBenchmark,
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
		return false, fail(call, contract.ConfirmationRequired, "zstd.confirm.required", "zstd.confirm.hint", fields{"Path": display(path)})
	}
	p := call.Printer
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("zstd.confirm.overwrite", fields{"Path": display(path)}),
		Facts:    []tui.Fact{{Label: p.T("zstd.confirm.output"), Value: display(path)}},
		Choices:  p.T("zstd.confirm.choices"),
		Yes:      p.T("zstd.confirm.yes"),
	})
	if err != nil {
		return false, fail(call, contract.Runtime, "zstd.error.runtime", "zstd.hint.runtime", nil)
	}
	if !yes {
		return false, fail(call, contract.ConfirmationRequired, "zstd.confirm.declined", "zstd.confirm.hint", fields{"Path": display(path)})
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
		return fail(call, client.CodeFileNotFound, "zstd.error.file_not_found", "zstd.hint.file_not_found", fields{"Path": display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return fail(call, client.CodePermissionDenied, "zstd.error.permission_denied", "zstd.hint.permission_denied", fields{"Path": display(perm.Path)})
	}
	var invalid *client.InvalidArchiveError
	if errors.As(err, &invalid) {
		return fail(call, client.CodeInvalidArchive, "zstd.error.invalid_archive", "zstd.hint.invalid_archive", fields{"Path": display(invalid.Path)})
	}
	var empty *client.EmptyOutputError
	if errors.As(err, &empty) {
		return fail(call, client.CodeEmptyOutput, "zstd.error.empty_output", "zstd.hint.empty_output", fields{"Path": display(empty.Path)})
	}
	var trainErr *client.InvalidTrainingError
	if errors.As(err, &trainErr) {
		return fail(call, client.CodeInvalidTraining, "zstd.error.invalid_training", "zstd.hint.invalid_training", fields{"Detail": i18n.Clip(trainErr.Detail)})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return fail(call, contract.ConfirmationRequired, "zstd.confirm.required", "zstd.confirm.hint", fields{"Path": display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return fail(call, client.CodeOutputConflict, "zstd.error.output_conflict", "zstd.hint.output_conflict", fields{"Path": display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "zstd.hint.input"
		if usage.HintKey != "" {
			hint = "zstd.hint." + usage.HintKey
		}
		return fail(call, contract.UsageInvalid, "zstd.error.usage", hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return fail(call, contract.Runtime, "zstd.error.runtime", "zstd.hint.runtime", nil)
}

func pendingForWrite(call provider.Call, overwrite bool) []pendingCheck {
	if overwrite {
		return []pendingCheck{{ID: "publication.rename", Message: call.Printer.T("zstd.pending.rename")}}
	}
	return []pendingCheck{{ID: "publication.link", Message: call.Printer.T("zstd.pending.link")}}
}

func parseLevel(call provider.Call) (int, error) {
	raw, ok := call.Flags["level"]
	if !ok || raw == "" {
		return 3, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 19 {
		return 0, &client.UsageError{HintKey: "level", Detail: "invalid --level value"}
	}
	return n, nil
}

func parseMaxDict(call provider.Call) (int, error) {
	raw, ok := call.Flags["maxdict"]
	if !ok || raw == "" {
		return client.DefaultMaxDict, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < client.MinMaxDict || n > client.MaxMaxDict {
		return 0, &client.UsageError{HintKey: "maxdict", Detail: "invalid --maxdict value"}
	}
	return n, nil
}

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}
