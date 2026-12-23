// Package zstd provides bounded local Zstandard commands through Nicely.
package zstd

import (
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/zstd/client"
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

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var notFound *client.FileNotFoundError
	if errors.As(err, &notFound) {
		return provider.Fail(call, client.CodeFileNotFound, "zstd.error.file_not_found", "zstd.hint.file_not_found", fields{"Path": provider.Display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return provider.Fail(call, client.CodePermissionDenied, "zstd.error.permission_denied", "zstd.hint.permission_denied", fields{"Path": provider.Display(perm.Path)})
	}
	var invalid *client.InvalidArchiveError
	if errors.As(err, &invalid) {
		return provider.Fail(call, client.CodeInvalidArchive, "zstd.error.invalid_archive", "zstd.hint.invalid_archive", fields{"Path": provider.Display(invalid.Path)})
	}
	var empty *client.EmptyOutputError
	if errors.As(err, &empty) {
		return provider.Fail(call, client.CodeEmptyOutput, "zstd.error.empty_output", "zstd.hint.empty_output", fields{"Path": provider.Display(empty.Path)})
	}
	var trainErr *client.InvalidTrainingError
	if errors.As(err, &trainErr) {
		msgKey := "zstd.error.training_failed"
		if trainErr.MsgKey != "" {
			msgKey = "zstd.error." + trainErr.MsgKey
		}
		return provider.Fail(call, client.CodeInvalidTraining, msgKey, "zstd.hint.invalid_training", nil)
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, client.CodeOutputConflict, "zstd.error.output_conflict", "zstd.hint.output_conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "zstd.hint.input"
		if usage.HintKey != "" {
			hint = "zstd.hint." + usage.HintKey
		}
		if usage.MsgKey != "" {
			return provider.Fail(call, contract.UsageInvalid, "zstd.error."+usage.MsgKey, hint, nil)
		}
		return provider.Fail(call, contract.UsageInvalid, "zstd.error.usage", hint, fields{"Detail": i18n.OutsideError(usage.Outside)})
	}
	return provider.Fail(call, contract.Runtime, "zstd.error.runtime", "zstd.hint.runtime", nil)
}

func parseLevel(call provider.Call) (int, error) {
	raw, ok := call.Flags["level"]
	if !ok || raw == "" {
		return 3, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 19 {
		return 0, &client.UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "invalid --level value"}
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
		return 0, &client.UsageError{HintKey: "maxdict", MsgKey: "invalid_maxdict", Detail: "invalid --maxdict value"}
	}
	return n, nil
}

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}
