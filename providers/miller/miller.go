// Package miller provides bounded record commands through Miller.
package miller

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/miller/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers one command for each verb of Miller.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

type fields = map[string]any

func handlers() map[string]provider.Handler {
	all := map[string]provider.Handler{}
	for _, verb := range client.Verbs() {
		run := records
		switch verb.Name {
		case "check":
			run = check
		case "split":
			run = split
		}
		all["miller "+verb.Name] = func(ctx context.Context, call provider.Call) contract.Outcome {
			return run(ctx, call, request(call, verb))
		}
	}
	return all
}

func newClient() client.Client { return client.Client{Manifest: manifest} }

func request(call provider.Call, verb client.Verb) client.Request {
	first := min(verb.Args, len(call.Args))
	return client.Request{
		Verb: verb, Args: call.Args[:first], Inputs: append([]string{}, call.Args[first:]...),
		Flags: call.Flags, Lists: call.Lists, Output: call.Flags["output"],
		Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true",
	}
}

func fail(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var occupied *client.OverwriteError
	if errors.As(err, &occupied) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(occupied.Path)})
	}
	var own *client.Error
	if !errors.As(err, &own) || own.Code == contract.Runtime {
		return provider.Fail(call, contract.Runtime, "miller.error.runtime", "miller.hint.runtime", nil)
	}
	data := fields{"Path": provider.Display(own.Path), "Detail": provider.Display(own.Detail)}
	if own.Code == contract.UsageInvalid {
		return provider.Fail(call, own.Code, "miller.error.usage", "miller.hint."+own.Hint, data)
	}
	id := strings.ToLower(strings.TrimPrefix(string(own.Code), "MILLER_"))
	hint := id
	if own.Hint == "line_end" || own.Hint == "hex" {
		hint = own.Hint
	}
	return provider.Fail(call, own.Code, "miller.error."+id, "miller.hint."+hint, data)
}

func records(ctx context.Context, call provider.Call, req client.Request) contract.Outcome {
	res, err := newClient().Run(ctx, call, req)
	var occupied *client.OverwriteError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, refused := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return refused
		}
		req.Force = true
		res, err = newClient().Run(ctx, call, req)
	}
	if err != nil {
		return fail(call, err)
	}
	data := fields{"inputs": req.Inputs}
	if req.Output != "" {
		data["output"] = req.Output
	}
	shown := fields{"Output": provider.Display(req.Output), "Size": call.Printer.Size(res.Bytes)}
	if req.DryRun {
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, []provider.PendingCheck{}
		text := "miller.text.plan_answer"
		if req.Output != "" {
			text = "miller.text.plan"
			data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		}
		provider.PrintLine(call, call.Printer.T(text, shown))
		return contract.Outcome{Data: data}
	}
	data["written"] = req.Output != ""
	if req.Output != "" {
		data["bytes_written"] = res.Bytes
	}
	answer(call, req, res, data)
	if req.Output != "" {
		provider.PrintLine(call, call.Printer.T("miller.text.done", shown))
	}
	return contract.Outcome{Data: data}
}

// answer adds the records or lines that come back, and prints one line for each.
func answer(call provider.Call, req client.Request, res client.Result, data fields) {
	switch {
	case req.Verb.Aux && res.Lines != nil:
		data["lines"], data["count"] = res.Lines, len(res.Lines)
		for _, line := range res.Lines {
			provider.PrintLine(call, client.Line(line))
		}
	case !req.Verb.Aux && res.Records != nil:
		data["records"], data["count"] = res.Records, len(res.Records)
		for _, record := range res.Records {
			provider.PrintLine(call, client.Line(string(record)))
		}
		if len(res.Records) == 0 {
			provider.PrintLine(call, call.Printer.T("miller.text.none", nil))
		}
	}
}

func check(ctx context.Context, call provider.Call, req client.Request) contract.Outcome {
	findings, err := newClient().Check(ctx, call, req)
	if err != nil {
		return fail(call, err)
	}
	for _, text := range findings {
		provider.PrintLine(call, client.Line(text))
	}
	provider.PrintLine(call, call.Printer.T("miller.text.valid", nil))
	return contract.Outcome{Data: fields{"inputs": req.Inputs, "valid": true, "findings": findings, "finding_count": len(findings)}}
}

func split(ctx context.Context, call provider.Call, req client.Request) contract.Outcome {
	res, err := newClient().Split(ctx, call, req, func(path string) error {
		if confirmed, refused := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
			return &client.WrapError{Outcome: refused}
		}
		return nil
	})
	return splitAnswer(call, req, res, err)
}

// splitAnswer reports each file that reached its path, also after a failure.
func splitAnswer(call provider.Call, req client.Request, res client.SplitResult, err error) contract.Outcome {
	done := res.Files
	if err != nil {
		done = res.Files[:res.Published]
	}
	outputs, total := []fields{}, int64(0)
	for _, f := range done {
		outputs = append(outputs, fields{"path": f.Path, "bytes_written": f.Bytes})
		total += f.Bytes
	}
	data := fields{"inputs": req.Inputs, "outputs": outputs, "files": len(outputs), "bytes_written": total}
	if err != nil {
		out := fail(call, err)
		if res.Published > 0 {
			out.Data = data
		}
		return out
	}
	text := "miller.text.done"
	if req.DryRun {
		text = "miller.text.plan"
		delete(data, "bytes_written")
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(call.Printer, res.Overwrite)
	}
	for _, f := range res.Files {
		provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(f.Path), "Size": call.Printer.Size(f.Bytes)}))
	}
	return contract.Outcome{Data: data}
}
