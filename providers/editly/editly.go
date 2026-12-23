// Package editly provides declarative video and GIF authoring through Nicely.
package editly

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/editly/client"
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

// Provider registers editly commands, locales, and skill.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"editly compose": runWrite(prepareCompose),
		"editly render":  runWrite(prepareRender),
		"editly status":  runStatus,
	},
}

type fields = map[string]any

type (
	execution func(context.Context, *client.Client) (client.RenderResult, error)
	prepareFn func(*request) execution
)

func runWrite(plan prepareFn) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := newRequest(call)
		execFn := plan(r)
		if r.err != nil {
			return r.failure(r.err)
		}
		c := client.New(call, manifest)
		if _, _, err := c.CheckPrograms(ctx); err != nil {
			return r.failure(err)
		}
		if r.is("dry-run") {
			return r.dryRun()
		}
		if r.confirmationNeeded() {
			if code, key := r.confirm(ctx); code != "" {
				return r.problem(code, key, "editly.confirm.hint", nil)
			}
		}
		res, err := execFn(ctx, c)
		if err != nil {
			return r.failure(err)
		}
		r.print(r.call.Printer.T("editly.text.rendered", fields{
			"Path":   display(res.Output),
			"Width":  res.Width,
			"Height": res.Height,
			"FPS":    res.FPS,
			"Size":   res.SizeBytes,
		}))
		data := fields{
			"output":     res.Output,
			"format":     res.Format,
			"width":      res.Width,
			"height":     res.Height,
			"fps":        res.FPS,
			"size_bytes": res.SizeBytes,
			"fast":       res.Fast,
		}
		if len(res.VerboseLines) > 0 {
			data["verbose_lines"] = res.VerboseLines
		}
		return contract.Outcome{Data: data, Effect: contract.NonRepeatableEffect}
	}
}

func prepareCompose(r *request) execution {
	clips := r.call.Args
	localInputs, remoteInputs, err := client.ValidateComposeClips(clips, r.common.AllowRemoteRequests)
	r.reject(err)
	if r.err != nil {
		return nil
	}
	r.clipCount = len(clips)
	r.network = len(remoteInputs) > 0 || client.IsHTTPURL(r.common.AudioFilePath)
	r.fast = r.common.Fast
	outPath := r.flag("output")
	if outPath == "" {
		outPath = client.DefaultOutputPath
	}
	allInputs := append([]string{}, localInputs...)
	if r.common.FontPath != "" {
		allInputs = append(allInputs, r.common.FontPath)
	}
	if r.common.AudioFilePath != "" && !client.IsHTTPURL(r.common.AudioFilePath) {
		allInputs = append(allInputs, r.common.AudioFilePath)
	}
	r.resolveAndCheckOutput(outPath, allInputs)
	if r.err != nil {
		return nil
	}
	req := client.ComposeReq{Clips: clips, Output: outPath, Common: r.common}
	return func(ctx context.Context, c *client.Client) (client.RenderResult, error) {
		return c.Compose(ctx, req)
	}
}

func prepareRender(r *request) execution {
	specPath := r.arg(0)
	if specPath == "" {
		r.invalid("spec", "required")
		return nil
	}
	spec, err := client.InspectSpec(specPath, r.common.AllowRemoteRequests, r.flag("output"), r.common)
	r.reject(err)
	if r.err != nil {
		return nil
	}
	for _, local := range spec.LocalInputs {
		r.reject(client.ValidateInputFile(local, "spec"))
	}
	if r.err != nil {
		return nil
	}
	r.specPath = specPath
	r.network = len(spec.RemoteInputs) > 0 || client.IsHTTPURL(r.common.AudioFilePath)
	r.fast = r.common.Fast || spec.Fast
	allInputs := append([]string{specPath}, spec.LocalInputs...)
	if r.common.FontPath != "" {
		allInputs = append(allInputs, r.common.FontPath)
	}
	if r.common.AudioFilePath != "" && !client.IsHTTPURL(r.common.AudioFilePath) {
		allInputs = append(allInputs, r.common.AudioFilePath)
	}
	r.resolveAndCheckOutput(spec.OutPath, allInputs)
	if r.err != nil {
		return nil
	}
	req := client.RenderReq{SpecPath: specPath, Output: r.flag("output"), Common: r.common}
	return func(ctx context.Context, c *client.Client) (client.RenderResult, error) {
		return c.Render(ctx, req)
	}
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "editly.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	facts := []tui.Fact{{Label: p.T("editly.confirm.output"), Value: display(r.target.Raw)}}
	if r.target.Resolved != "" && r.target.Resolved != r.target.Raw {
		facts = append(facts, tui.Fact{Label: p.T("editly.confirm.resolved_output"), Value: display(r.target.Resolved)})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T("editly.confirm.overwrite"),
		Facts:    facts,
		Choices:  p.T("editly.confirm.choices"),
		Yes:      p.T("editly.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "editly.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "editly.confirm.declined"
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
		Code: code, Message: r.call.Printer.T(message, data), Hint: r.call.Printer.T(hint, data),
	}}}
}

func (r *request) failure(err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var missing *client.FileNotFoundError
	if errors.As(err, &missing) {
		if missing.Path != "" {
			return r.problem(client.CodeFileNotFound, "editly.error.file", "editly.hint.file", fields{"Path": display(missing.Path)})
		}
		return r.problem(client.CodeFileNotFound, "editly.error.file_unknown", "editly.hint.file", nil)
	}
	var specErr *client.InvalidSpecError
	if errors.As(err, &specErr) {
		hint := "editly.hint.spec"
		if specErr.HintKey != "" {
			hint = "editly.hint." + specErr.HintKey
		}
		if specErr.MsgKey != "" {
			data := fields{}
			if specErr.Field != "" {
				data["Field"] = specErr.Field
			}
			if specErr.Layer != "" {
				data["Layer"] = specErr.Layer
			}
			if specErr.OutsideErr != nil {
				data["Detail"] = i18n.OutsideError(specErr.OutsideErr)
			}
			return r.problem(client.CodeInvalidSpec, "editly.error."+specErr.MsgKey, hint, data)
		}
		return r.problem(client.CodeInvalidSpec, "editly.error.spec", hint, fields{"Detail": i18n.Clip(specErr.Outside)})
	}
	var clipErr *client.InvalidClipError
	if errors.As(err, &clipErr) {
		return r.problem(client.CodeInvalidClip, "editly.error.clip", "editly.hint.clip", fields{"Detail": i18n.Clip(clipErr.Outside)})
	}
	var trErr *client.InvalidTransitionError
	if errors.As(err, &trErr) {
		return r.problem(client.CodeInvalidTransition, "editly.error.transition", "editly.hint.transition", nil)
	}
	var remoteErr *client.RemoteRequestsDeniedError
	if errors.As(err, &remoteErr) {
		return r.problem(client.CodeRemoteRequestsDenied, "editly.error.remote", "editly.hint.remote", nil)
	}
	var dispErr *client.DisplayUnavailableError
	if errors.As(err, &dispErr) {
		return r.problem(client.CodeDisplayUnavailable, "editly.error.display", "editly.hint.display", nil)
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for k, v := range usage.HintData {
			data[k] = v
		}
		msg, hint := "editly.error.usage", "editly.hint.usage"
		if usage.Name != "" {
			msg = "editly.error.field"
		} else if usage.Outside != "" {
			data["Detail"] = i18n.Clip(usage.Outside)
			msg = "editly.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "editly.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, msg, hint, data)
	}
	var rtErr *client.RuntimeError
	if errors.As(err, &rtErr) && r.common.Verbose && rtErr.DetailText != "" {
		return r.problem(contract.Runtime, "editly.error.runtime_detail", "editly.hint.runtime_verbose", fields{"Detail": i18n.Clip(rtErr.DetailText)})
	}
	return r.problem(contract.Runtime, "editly.error.runtime", "editly.hint.runtime", nil)
}
