// Package autoeditor provides bounded auto-editor media operations through Nicely.
package autoeditor

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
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

// Provider registers the autoeditor commands and catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"autoeditor info media":         handler(infoMedia, false),
		"autoeditor info encoders":      handler(infoFormats("encoders"), false),
		"autoeditor info decoders":      handler(infoFormats("decoders"), false),
		"autoeditor info codecs":        handler(infoFormats("codecs"), false),
		"autoeditor desc":               handler(descMedia, false),
		"autoeditor levels":             handler(levelsMedia, false),
		"autoeditor subdump":            handler(subdumpMedia, false),
		"autoeditor cache list":         handler(cacheList, false),
		"autoeditor cache clear":        handler(cacheClear, true),
		"autoeditor whisper transcribe": handler(whisperTranscribe, false),
		"autoeditor whisper write":      handler(whisperWrite, true),
		"autoeditor preview":            handler(previewMedia, false),
		"autoeditor edit":               handler(editMedia, true),
		"autoeditor export":             handler(exportTimeline, true),
		"autoeditor clip-sequence":      handler(clipSequence, true),
		"autoeditor edit-url":           handler(editURL, true),
	},
}

type fields = map[string]any

type report struct {
	data     any
	lines    []string
	warnings []string
}

type (
	execution func(context.Context, *client.Client) (report, error)
	prepare   func(*request) execution
)

func handler(plan prepare, writes bool) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := newRequest(call, writes)
		run := plan(r)
		r.checkFiles()
		if r.err != nil {
			return r.failure(r.err)
		}
		c := client.New(call, manifest)
		if writes {
			r.checkOutput()
			if r.err != nil {
				return r.failure(r.err)
			}
			files := append([]string{r.output}, r.sidecarTargets...)
			files = append(files, r.existingClips...)
			var err error
			ctx, err = platform.PrepareOutputs(ctx, files)
			if err != nil {
				return r.failure(err)
			}
			for _, bin := range r.programs {
				if err := c.CheckProgram(ctx, bin); err != nil {
					return r.failure(err)
				}
			}
			if r.is("dry-run") {
				return r.dryRun()
			}
			if r.confirmationNeeded() {
				if code, key := r.confirm(ctx); code != "" {
					return r.problem(code, key, "autoeditor.confirm.hint", nil)
				}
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
		if len(result.warnings) > 0 {
			outcome.Warnings = []contract.Problem{r.warning(result.warnings)}
		}
		return provider.PublicationWarnings(ctx, call, outcome)
	}
}

func (r *request) confirmationNeeded() bool {
	return r.change != "" && !r.is("force")
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "autoeditor.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	var facts []tui.Fact
	if r.output != "" {
		facts = append(facts, tui.Fact{Label: p.T("autoeditor.confirm.output"), Value: display(r.output)})
	}
	if len(r.staleCandidates) > 0 {
		facts = append(facts, tui.Fact{
			Label: p.T("autoeditor.confirm.delete_clips"),
			Value: display(strings.Join(r.staleCandidates, ", ")),
		})
	}
	if len(r.sidecarTargets) > 0 {
		facts = append(facts, tui.Fact{
			Label: p.T("autoeditor.confirm.sidecars"),
			Value: display(strings.Join(r.sidecarTargets, ", ")),
		})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T(r.change),
		Facts:    facts,
		Choices:  p.T("autoeditor.confirm.choices"),
		Yes:      p.T("autoeditor.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "autoeditor.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "autoeditor.confirm.declined"
	default:
		return "", ""
	}
}

func (r *request) print(line string) {
	if !r.call.JSON {
		_, _ = fmt.Fprintln(r.call.Stdout, line)
	}
}

func (r *request) text(id string, data fields) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.T(id, data)}
}

func (r *request) count(id string, n int) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.N(id, n)}
}

func (r *request) warning(messages []string) contract.Problem {
	detail := i18n.Clip(strings.Join(messages, "; "))
	return contract.Problem{
		Code:    client.WarnAutoEditorWarnings,
		Message: r.call.Printer.T("autoeditor.warning.autoeditor", fields{"Detail": detail}),
		Hint:    r.call.Printer.T("autoeditor.warning.hint"),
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
	var missing *client.FileNotFoundError
	if errors.As(err, &missing) {
		path := missing.Path
		if path == "" {
			path = r.primaryInput()
		}
		return r.problem(client.CodeFileNotFound, "autoeditor.error.file", "autoeditor.hint.file", fields{"Path": display(path)})
	}
	var invalid *client.InvalidMediaError
	if errors.As(err, &invalid) {
		path := invalid.Path
		if path == "" {
			path = r.primaryInput()
		}
		return r.problem(client.CodeInvalidMedia, "autoeditor.error.invalid_media", "autoeditor.hint.invalid_media", fields{"Path": display(path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for name, value := range usage.HintData {
			data[name] = value
		}
		message, hint := "autoeditor.error.usage", "autoeditor.hint.usage"
		if usage.Name != "" {
			message = "autoeditor.error.field"
		} else if usage.Reason != "" {
			data["Detail"] = i18n.Clip(usage.Reason)
			message = "autoeditor.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "autoeditor.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, message, hint, data)
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code := contract.Code(coded.Code())
		if id, found := errorCatalog[code]; found {
			return r.problem(code, "autoeditor.error."+id, "autoeditor.hint."+id, nil)
		}
	}
	return r.problem(contract.Runtime, "autoeditor.error.runtime", "autoeditor.hint.runtime", nil)
}

var errorCatalog = map[contract.Code]string{
	client.CodeEmptyTimeline:      "empty_timeline",
	client.CodeWhisperModelFailed: "whisper_model",
	client.CodeDownloadFailed:     "download",
	contract.AuthRejected:         "auth_rejected",
}
