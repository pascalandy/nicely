// Package qsv provides local CSV commands through qsv, without its functions that need a download or a server.
package qsv

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/qsv/client"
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

// Provider registers the qsv commands and their catalogs.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

type fields = map[string]any

func handlers() map[string]provider.Handler {
	all := map[string]provider.Handler{}
	for name := range client.Ops {
		all["qsv "+name] = handler(name)
	}
	return all
}

func request(name string, call provider.Call) client.Request {
	req := client.Request{
		Op: name, Args: map[string]string{}, Flags: call.Flags,
		Force: call.Flags["force"] == "true", DryRun: call.Flags["dry-run"] == "true",
	}
	args := call.Args
	for _, arg := range strings.Fields(client.Ops[name].Args) {
		switch {
		case arg == "inputs":
			req.Inputs, args = args, nil
		case len(args) > 0:
			req.Args[arg], args = args[0], args[1:]
		}
	}
	return req
}

func handler(name string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		cl := client.Client{Manifest: manifest}
		req := request(name, call)
		res, err := cl.Run(ctx, call, req)
		var occupied *client.OverwriteRequiredError
		if errors.As(err, &occupied) && !req.DryRun && !req.Force {
			confirmed, refused := provider.ConfirmOverwrite(ctx, call, occupied.Path)
			if !confirmed {
				return refused
			}
			req = request(name, call)
			req.Force = true
			res, err = cl.Run(ctx, call, req)
		}
		if err != nil {
			return fail(call, err)
		}
		return answer(name, call, req, res)
	}
}

func answer(name string, call provider.Call, req client.Request, res client.Result) contract.Outcome {
	p := call.Printer
	out := contract.Outcome{Data: res.Data}
	for _, note := range res.Notes {
		data := fields{"Detail": provider.Display(note)}
		out.Warnings = append(out.Warnings, contract.Problem{Code: client.CodeNote, Message: p.T("qsv.note", data), Hint: p.T("qsv.hint.note")})
	}
	op := client.Ops[name]
	switch {
	case req.DryRun:
		res.Data["dry_run"] = true
		res.Data["pending_checks"] = pending(p, op, res)
		if op.Writes() {
			res.Data["overwrite"] = res.Overwrite
		}
		provider.PrintLine(call, p.T("qsv.text.dry_run"))
		if len(res.Files) > 0 {
			provider.PrintLine(call, safe(strings.Join(res.Files, "\n")))
		}
	case res.Text != "":
		provider.PrintLine(call, safe(res.Text))
	case op.Writes():
		target := req.Args["out"]
		if target == "" {
			target = req.Args["folder"]
		}
		provider.PrintLine(call, p.T("qsv.text.written", fields{"Output": provider.Display(target), "Size": p.Size(res.Bytes)}))
	default:
		provider.PrintLine(call, p.T("qsv.text.done", fields{"Facts": safe(client.Summary(res.Data))}))
	}
	return out
}

func pending(p *i18n.Printer, op client.Op, res client.Result) []provider.PendingCheck {
	var checks []provider.PendingCheck
	if op.NoTrial {
		checks = append(checks, provider.PendingCheck{ID: "qsv.programs", Message: p.T("qsv.pending.programs")})
	}
	if !op.Writes() {
		return append(checks, provider.PendingCheck{ID: "qsv.store", Message: p.T("qsv.pending.store")})
	}
	return append(checks, provider.PendingWrite(p, res.Overwrite)...)
}

// safe keeps tabs and line breaks, and escapes each other control character of the data.
func safe(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(client.Line(line))
	}
	return b.String()
}
