// Package taskwarrior provides local commands that add, change, list, and count the tasks of Taskwarrior.
package taskwarrior

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the taskwarrior commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"taskwarrior report": read(report), "taskwarrior export": read(export), "taskwarrior count": read(count),
	"taskwarrior ids": read(ids), "taskwarrior uuids": read(uuids), "taskwarrior values": read(values),
	"taskwarrior get": read(get), "taskwarrior info": read(info), "taskwarrior projects": read(projects),
	"taskwarrior tags": read(tags), "taskwarrior summary": read(summary), "taskwarrior stats": read(stats),
	"taskwarrior history": read(history), "taskwarrior history-chart": read(historyChart), "taskwarrior burndown": read(burndown),
	"taskwarrior timesheet": read(timesheet), "taskwarrior calendar": read(calendar), "taskwarrior calculate": read(calculate),
	"taskwarrior check": read(check), "taskwarrior reports": read(reports), "taskwarrior columns": read(columns),
	"taskwarrior udas": read(udas), "taskwarrior colors": read(colors),
	"taskwarrior config list": read(configList), "taskwarrior config set": write(configSet), "taskwarrior config unset": write(configUnset),
	"taskwarrior context list": read(contextList), "taskwarrior context show": read(contextShow),
	"taskwarrior context define": write(contextEdit("define")), "taskwarrior context use": write(contextEdit("set")),
	"taskwarrior context none": write(contextEdit("none")), "taskwarrior context delete": write(contextEdit("delete")),
	"taskwarrior add": create("add"), "taskwarrior log": create("log"), "taskwarrior duplicate": create("duplicate"),
	"taskwarrior modify": write(modify), "taskwarrior append": write(texted("append", false)), "taskwarrior prepend": write(texted("prepend", true)),
	"taskwarrior annotate": write(texted("annotate", false)), "taskwarrior denotate": write(texted("denotate", true)),
	"taskwarrior start": write(plain("start", false)), "taskwarrior stop": write(plain("stop", false)), "taskwarrior done": write(plain("done", false)),
	"taskwarrior delete": write(plain("delete", true)), "taskwarrior purge": write(plain("purge", true)),
	"taskwarrior undo": write(undo), "taskwarrior refresh": write(refresh), "taskwarrior import": write(importJSON),
	"taskwarrior import-v2": write(importV2), "taskwarrior sync": write(syncLocal),
}}

type fields = map[string]any

// job is one call of the client. The flag force is true once the caller authorized the write.
type job func(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error)

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var consent *client.ConsentError
	var refused *client.CodeError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &consent):
		return provider.Fail(call, contract.ConfirmationRequired, "taskwarrior.consent."+consent.Reason, "taskwarrior.consent.hint", about(consent))
	case errors.As(err, &refused):
		return provider.Fail(call, refused.Code, "taskwarrior.error."+refused.Reason, "taskwarrior.hint."+refused.Reason, fields{"Detail": provider.Display(refused.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "taskwarrior.error.invalid", "taskwarrior.hint."+invalid.Hint, fields{"Detail": provider.Display(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "taskwarrior.error.runtime", "taskwarrior.hint.runtime", nil)
}

func about(c *client.ConsentError) fields {
	return fields{"Detail": provider.Display(c.Detail), "Total": c.Count}
}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func place(call provider.Call) client.Place {
	return client.Place{Data: call.Flags["data"], RC: call.Flags["taskrc"]}
}

// read answers with what the client gives, and prints it for a human.
func read(work job) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		res, err := work(ctx, call, client.Client{Manifest: manifest}, false)
		if err != nil {
			return failure(call, err)
		}
		return answer(call, res)
	}
}

func answer(call provider.Call, res any) contract.Outcome {
	data, err := object(res)
	if err != nil {
		return failure(call, err)
	}
	show(call, data)
	return contract.Outcome{Data: data}
}

// agree runs work, and once more with force after a human typed yes. Without a terminal, it refuses.
func agree(ctx context.Context, call provider.Call, work func(force bool) (any, error)) (any, *contract.Outcome) {
	res, err := work(on(call, "force"))
	var consent *client.ConsentError
	if errors.As(err, &consent) && call.Mode == contract.Interactive && !on(call, "dry-run") {
		p := call.Printer
		yes, asked := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: p.T("taskwarrior.consent.ask", about(consent)),
			Facts:    []tui.Fact{{Label: p.T("taskwarrior.consent.label"), Value: p.T("taskwarrior.consent."+consent.Reason, about(consent))}},
			Choices:  p.T("confirm.choices"),
			Yes:      p.T("confirm.yes"),
		})
		if asked == nil && yes {
			res, err = work(true)
		}
	}
	if err != nil {
		out := failure(call, err)
		return nil, &out
	}
	return res, nil
}

// write answers with what changed. A dry run gives the same answer from a private copy.
func write(work job) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		res, refused := agree(ctx, call, func(force bool) (any, error) {
			return work(ctx, call, client.Client{Manifest: manifest}, force)
		})
		if refused != nil {
			return *refused
		}
		data, err := object(res)
		if err != nil {
			return failure(call, err)
		}
		if on(call, "dry-run") {
			data["dry_run"], data["pending_checks"] = true, pending(call)
			provider.PrintLine(call, call.Printer.T("taskwarrior.text.plan"))
		}
		show(call, data)
		return contract.Outcome{Data: data}
	}
}

func pending(call provider.Call) []provider.PendingCheck {
	return []provider.PendingCheck{{ID: "taskwarrior.write", Message: call.Printer.T("taskwarrior.pending.write")}}
}

// object gives the keys of an answer. Numbers keep their exact text.
func object(value any) (fields, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var data fields
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return data, d.Decode(&data)
}
