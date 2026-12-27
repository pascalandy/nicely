// Package handbrake provides bounded HandBrakeCLI operations through Nicely.
package handbrake

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/handbrake/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the handbrake commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"handbrake scan":             handler(scanMedia, false),
		"handbrake preset list":      handler(listPresets, false),
		"handbrake preset export":    handler(exportPreset, false),
		"handbrake preset write":     handler(writePreset, true),
		"handbrake encoder presets":  handler(encoderCapability((*client.Client).ListEncoderPresets), false),
		"handbrake encoder tunes":    handler(encoderCapability((*client.Client).ListEncoderTunes), false),
		"handbrake encoder profiles": handler(encoderCapability((*client.Client).ListEncoderProfiles), false),
		"handbrake encoder levels":   handler(encoderCapability((*client.Client).ListEncoderLevels), false),
		"handbrake encode":           handler(encodeMedia, true),
		"handbrake queue run":        handler(runQueue, true),
	},
}

type fields = map[string]any

type report struct {
	data  fields
	lines []string
}

type (
	execution func(context.Context, *client.Client) (report, error)
	prepare   func(*request) execution
)

func handler(plan prepare, writes bool) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := newRequest(call)
		run := plan(r)
		if r.err != nil {
			return r.failure(r.err)
		}
		c := client.New(call, manifest)
		if writes {
			r.checkOutputs()
			if r.err != nil {
				return r.failure(r.err)
			}
			var err error
			ctx, err = platform.PrepareOutputs(ctx, r.outputs)
			if err != nil {
				return r.failure(err)
			}
			if err := c.CheckProgram(ctx); err != nil {
				return r.failure(err)
			}
			if r.is("dry-run") {
				return r.dryRun()
			}
			if r.is("force") {
				r.allowOverwrite = true
			}
			if r.confirmationNeeded() {
				if code, key := r.confirm(ctx); code != "" {
					return r.problem(code, key, "handbrake.confirm.hint", nil)
				}
				r.allowOverwrite = true
			}
		}
		result, err := run(ctx, c)
		if err != nil {
			return r.failure(err)
		}
		for _, line := range result.lines {
			r.print(line)
		}
		outcome := contract.Outcome{Data: result.data}
		if writes {
			outcome.Effect = contract.NonRepeatableEffect
		}
		return provider.PublicationWarnings(ctx, call, outcome)
	}
}

func (r *request) confirmationNeeded() bool {
	return r.conflict && !r.is("force")
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "handbrake.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	var facts []tui.Fact
	for _, out := range r.outputs {
		facts = append(facts, tui.Fact{Label: p.T("handbrake.confirm.output"), Value: display(out)})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T("handbrake.confirm.overwrite"),
		Facts:    facts,
		Choices:  p.T("handbrake.confirm.choices"),
		Yes:      p.T("handbrake.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "handbrake.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "handbrake.confirm.declined"
	default:
		return "", ""
	}
}

func (r *request) print(line string) {
	if !r.call.JSON {
		_, _ = fmt.Fprintln(r.call.Stdout, line)
	}
}

func display(value string) string {
	return strconv.QuoteToGraphic(i18n.Clip(value))
}

func (r *request) problem(code contract.Code, message, hint string, data fields) contract.Outcome {
	return contract.Outcome{Errors: []contract.Problem{{
		Code:    code,
		Message: r.call.Printer.T(message, data),
		Hint:    r.call.Printer.T(hint, data),
	}}}
}

func (r *request) failure(err error) contract.Outcome {
	if out, ok := provider.PublicationFailure(r.call, err); ok {
		return out
	}
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var confirm *client.ConfirmationRequiredError
	if errors.As(err, &confirm) {
		return r.problem(contract.ConfirmationRequired, "handbrake.confirm.required", "handbrake.confirm.hint", nil)
	}
	var missing *client.FileNotFoundError
	if errors.As(err, &missing) {
		path := r.input
		if missing.Path != "" {
			path = missing.Path
		}
		return r.problem(client.CodeFileNotFound, "handbrake.error.file", "handbrake.hint.file", fields{"Path": display(path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for name, value := range usage.HintData {
			data[name] = value
		}
		message, hint := "handbrake.error.usage", "handbrake.hint.usage"
		if usage.Name != "" {
			message = "handbrake.error.field"
		} else if usage.Reason != "" {
			data["Detail"] = i18n.Clip(usage.Reason)
			message = "handbrake.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "handbrake.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, message, hint, data)
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code := contract.Code(coded.Code())
		if id, found := errorCatalog[code]; found {
			return r.problem(code, "handbrake.error."+id, "handbrake.hint."+id, nil)
		}
	}
	return r.problem(contract.Runtime, "handbrake.error.runtime", "handbrake.hint.runtime", nil)
}

var errorCatalog = map[contract.Code]string{
	client.CodeNoTitle:             "no_title",
	client.CodeInvalidPreset:       "invalid_preset",
	client.CodePresetImportFailed:  "preset_import",
	client.CodeInvalidQueue:        "invalid_queue",
	client.CodeIncompatibleOptions: "incompatible",
	client.CodeHardwareUnavailable: "hardware",
	client.CodeEncodeFailed:        "encode",
}
