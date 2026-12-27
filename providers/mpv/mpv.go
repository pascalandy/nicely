// Package mpv provides bounded media inspection, playback, encoding, and extraction through Nicely.
package mpv

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/mpv/client"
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

// Provider registers the mpv commands, catalogs, and skill.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"mpv inspect":       handler(inspectMedia, false),
		"mpv play":          handler(playMedia, true),
		"mpv encode":        handler(encodeMedia, true),
		"mpv frame extract": handler(extractFrames, true),
		"mpv audio extract": handler(extractAudio, true),
		"mpv stream dump":   handler(dumpStream, true),
		"mpv stream record": handler(recordStream, true),
		"mpv stats":         handler(dumpStats, true),
		"mpv list":          handler(listCapabilities, false),
	},
}

type fields = map[string]any

type report struct {
	data    any
	results []contract.Item
	errs    []contract.Problem
	lines   []string
}

type (
	execution func(context.Context, *client.Client) (report, error)
	prepare   func(*request) execution
)

func handler(plan prepare, writes bool) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := newRequest(call, writes)
		run := plan(r)
		if r.err != nil {
			return r.failure(r.err)
		}
		c := client.New(call, manifest)
		if writes {
			r.checkOutput()
			if r.err != nil {
				return r.failure(r.err)
			}
			var err error
			if r.isDirOutput {
				ctx, err = platform.PrepareOutputs(ctx, nil, r.output)
			} else if !r.isSocketOutput {
				ctx, err = platform.PrepareOutputs(ctx, []string{r.output})
			}
			if err != nil {
				return r.failure(err)
			}
			if err := c.CheckProgram(ctx); err != nil {
				return r.failure(err)
			}
			if r.is("dry-run") {
				return r.dryRun()
			}
			if r.confirmationNeeded() {
				if code, key := r.confirm(ctx); code != "" {
					return r.problem(code, key, "mpv.confirm.hint", nil)
				}
				r.confirmed = true
			}
		}
		result, err := run(ctx, c)
		if err != nil {
			return r.failure(err)
		}
		for _, line := range result.lines {
			r.print(line)
		}
		outcome := contract.Outcome{Data: result.data, Results: result.results, Errors: result.errs}
		if writes && (!r.optionalOutput || r.output != "") {
			outcome.Effect = contract.NonRepeatableEffect
		}
		return provider.PublicationWarnings(ctx, call, outcome)
	}
}

func (r *request) confirmationNeeded() bool {
	return r.change != "" && !r.is("force")
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "mpv.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	facts := []tui.Fact{{Label: p.T("mpv.confirm.output"), Value: display(r.output)}}
	if r.conflict && r.change != "mpv.confirm.overwrite" && r.change != "mpv.confirm.frames" && r.change != "mpv.confirm.ipc_socket" {
		facts = append(facts, tui.Fact{Label: p.T("mpv.confirm.existing"), Value: p.T("mpv.confirm.replace_outputs")})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T(r.change),
		Facts:    facts,
		Choices:  p.T("mpv.confirm.choices"),
		Yes:      p.T("mpv.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "mpv.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "mpv.confirm.declined"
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

func (r *request) plural(id string, count int, data fields) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.N(id, count, data)}
}

func display(value string) string {
	return strconv.QuoteToGraphic(i18n.Clip(value))
}

func (r *request) makeProblem(code contract.Code, message, hint string, data fields) contract.Problem {
	return contract.Problem{
		Code:    code,
		Message: r.call.Printer.T(message, data),
		Hint:    r.call.Printer.T(hint, data),
	}
}

func (r *request) problem(code contract.Code, message, hint string, data fields) contract.Outcome {
	return contract.Outcome{Errors: []contract.Problem{r.makeProblem(code, message, hint, data)}}
}

func (r *request) failure(err error) contract.Outcome {
	if out, ok := provider.PublicationFailure(r.call, err); ok {
		return out
	}
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var conflict *client.OverwriteConflictError
	if errors.As(err, &conflict) {
		return r.problem(contract.ConfirmationRequired, "mpv.confirm.required", "mpv.confirm.hint", nil)
	}
	var missing *client.FileNotFoundError
	if errors.As(err, &missing) {
		path := r.input
		if missing.Path != "" {
			path = missing.Path
		}
		return r.problem(client.CodeFileNotFound, "mpv.error.file", "mpv.hint.file", fields{"Path": display(path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for name, value := range usage.HintData {
			data[name] = value
		}
		message, hint := "mpv.error.usage", "mpv.hint.usage"
		if usage.Name != "" {
			message = "mpv.error.field"
		} else if usage.Reason != "" {
			data["Detail"] = i18n.Clip(usage.Reason)
			message = "mpv.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "mpv.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, message, hint, data)
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code := contract.Code(coded.Code())
		if id, found := errorCatalog[code]; found {
			return r.problem(code, "mpv.error."+id, "mpv.hint."+id, nil)
		}
	}
	return r.problem(contract.Runtime, "mpv.error.runtime", "mpv.hint.runtime", nil)
}

var errorCatalog = map[contract.Code]string{
	client.CodeInvalidMedia:    "media",
	client.CodeCodecNotFound:   "codec",
	client.CodeFormatNotFound:  "format",
	client.CodeNoVideo:         "no_video",
	client.CodeNoAudio:         "no_audio",
	client.CodeOutputFailed:    "output",
	client.CodePartialPlayback: "partial",
	client.CodeIPCFailed:       "ipc",
}
