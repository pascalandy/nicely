// Package jq provides bounded local JSON commands through jq.
package jq

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/jq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the jq commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"jq query":     values(client.Query),
		"jq lines":     values(client.Lines),
		"jq stream":    values(client.Stream),
		"jq transform": write(client.Transform),
		"jq text":      write(client.Text),
		"jq build":     write(client.Build),
		"jq seq":       write(client.Seq),
		"jq check":     check,
		"jq test":      test,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func fail(call provider.Call, err error) contract.Outcome {
	answer := func(code contract.Code, id string, data fields) contract.Outcome {
		return provider.Fail(call, code, "jq.error."+id, "jq.hint."+id, data)
	}
	path := func(p string) fields { return fields{"Path": provider.Display(p)} }
	var (
		wrapped   *client.WrapOutcomeError
		missing   *client.FileNotFoundError
		denied    *client.PermissionDeniedError
		input     *client.InvalidInputError
		syntax    *client.InvalidFilterError
		failed    *client.FilterFailedError
		empty     *client.EmptyOutputError
		overwrite *client.OverwriteRequiredError
		conflict  *client.OutputConflictError
		usage     *client.UsageError
	)
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &missing):
		return answer(client.CodeFileNotFound, "file_not_found", path(missing.Path))
	case errors.As(err, &denied):
		return answer(client.CodePermissionDenied, "permission_denied", path(denied.Path))
	case errors.As(err, &input):
		data := path(input.Path)
		data["Detail"] = provider.Display(input.Detail)
		return answer(client.CodeInvalidInput, "invalid_input", data)
	case errors.As(err, &syntax):
		return answer(client.CodeInvalidFilter, "invalid_filter", fields{"Detail": provider.Display(syntax.Detail)})
	case errors.As(err, &failed):
		return answer(client.CodeFilterFailed, "filter_failed", fields{"Detail": provider.Display(failed.Detail)})
	case errors.As(err, &empty):
		return answer(client.CodeEmptyOutput, "empty_output", nil)
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", path(overwrite.Path))
	case errors.As(err, &conflict):
		return answer(client.CodeOutputConflict, "output_conflict", path(conflict.Path))
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "jq.error.usage", "jq.hint."+usage.Hint, fields{"Detail": provider.Display(usage.Detail)})
	}
	return answer(contract.Runtime, "runtime", nil)
}

func at(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// request reads the flags that the commands share. A command declares only the flags that it takes.
func request(call provider.Call, mode client.Mode) client.Request {
	on := func(name string) bool { return call.Flags[name] == "true" }
	return client.Request{
		Mode: mode, Filter: at(call.Args, 0),
		Slurp: on("slurp"), Compact: on("compact"), Tab: on("tab"), SortKeys: on("sort-keys"),
		ASCII: on("ascii"), NUL: on("nul"), KeepErrors: on("keep-errors"),
		Indent: call.Flags["indent"], Library: call.Flags["library"],
		Text: call.Lists["arg"], JSON: call.Lists["json-arg"],
		JSONFiles: call.Lists["json-file"], TextFiles: call.Lists["text-file"],
		Force: on("force"), DryRun: on("dry-run"),
	}
}

func reading(call provider.Call, mode client.Mode) client.Request {
	req := request(call, mode)
	if len(call.Args) > 1 {
		req.Inputs = call.Args[1:]
	}
	return req
}

func values(mode client.Mode) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		found, err := newClient().Values(ctx, call, reading(call, mode))
		if err != nil {
			return fail(call, err)
		}
		for _, v := range found {
			provider.PrintLine(call, client.Line(v))
		}
		if len(found) == 0 {
			provider.PrintLine(call, call.Printer.T("jq.text.no_value"))
		}
		return contract.Outcome{Data: fields{"values": found, "count": len(found)}}
	}
}

func write(mode client.Mode) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		req := request(call, mode)
		data := fields{}
		if mode == client.Build {
			req.Output = at(call.Args, 1)
		} else {
			req.Inputs, req.Output = []string{at(call.Args, 1)}, at(call.Args, 2)
			data["input"] = req.Inputs[0]
		}
		data["output"] = req.Output
		res, err := newClient().Write(ctx, call, req)
		var occupied *client.OverwriteRequiredError
		if errors.As(err, &occupied) && !req.DryRun && !req.Force {
			confirmed, refused := provider.ConfirmOverwrite(ctx, call, req.Output)
			if !confirmed {
				return refused
			}
			req.Force = true
			res, err = newClient().Write(ctx, call, req)
		}
		if err != nil {
			return fail(call, err)
		}
		shown := fields{"Output": provider.Display(req.Output), "Size": call.Printer.Size(res.Bytes)}
		if req.DryRun {
			provider.PrintLine(call, call.Printer.T("jq.text.write_dry_run", shown))
			data["dry_run"], data["overwrite"] = true, res.Overwrite
			data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
			return contract.Outcome{Data: data}
		}
		provider.PrintLine(call, call.Printer.T("jq.text.write_done", shown))
		data["bytes_written"] = res.Bytes
		if mode != client.Text {
			data["count"] = res.Count
		}
		return contract.Outcome{Data: data}
	}
}

func check(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Check(ctx, call, reading(call, client.Check))
	if err != nil {
		return fail(call, err)
	}
	text := "jq.text.check_false"
	if res.Passed {
		text = "jq.text.check_true"
	}
	provider.PrintLine(call, call.Printer.T(text))
	return contract.Outcome{Data: fields{"passed": res.Passed, "count": res.Count}}
}

func test(ctx context.Context, call provider.Call) contract.Outcome {
	path := at(call.Args, 0)
	res, err := newClient().Test(ctx, call, path)
	if err != nil {
		return fail(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jq.text.test_done", fields{
		"Input": provider.Display(path), "Succeeded": res.Succeeded, "Total": res.Total,
	}))
	return contract.Outcome{Data: fields{
		"input": path, "passed": res.Passed(), "total": res.Total,
		"succeeded": res.Succeeded, "malformed": res.Malformed, "skipped": res.Skipped,
	}}
}
