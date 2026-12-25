// Package sqlite provides local commands that read, change, copy and check SQLite databases with sqlite3.
package sqlite

import (
	"context"
	"embed"
	"encoding/json"
	"errors"

	"github.com/pascalandy/nicely/providers/sqlite/client"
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

// Provider registers the sqlite commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"sqlite query": read(query), "sqlite explain": read(explain), "sqlite advise": read(advise), "sqlite schema": read(schema),
	"sqlite tables": read(tables), "sqlite indexes": read(indexes), "sqlite info": read(info), "sqlite usage": read(usage),
	"sqlite check": read(check), "sqlite lint": read(lint), "sqlite hash": read(hash), "sqlite archive list": read(archiveList),
	"sqlite export": write(export), "sqlite build": write(build), "sqlite dump": write(dump), "sqlite recover": write(recoverRows),
	"sqlite backup": write(backup), "sqlite clone": write(clone), "sqlite hexdump": write(hexdump), "sqlite changeset": write(changeset),
	"sqlite archive create": write(archiveCreate), "sqlite archive extract": write(archiveExtract),
	"sqlite execute": write(execute), "sqlite restore": write(restore), "sqlite import": write(importRows),
	"sqlite archive add": write(archiveAdd), "sqlite archive remove": write(archiveRemove),
}}

type fields = map[string]any

// job is one call of the client. The flag force is true once the caller authorized the write.
type job func(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error)

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var refused *client.CodeError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &refused):
		return provider.Fail(call, refused.Code, "sqlite.error."+refused.Reason, "sqlite.hint."+refused.Reason, fields{"Detail": provider.Display(refused.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "sqlite.error.invalid", "sqlite.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "sqlite.error.runtime", "sqlite.hint.runtime", nil)
}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

// read answers with what the client gives, and prints it for a human.
func read(work job) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		res, err := work(ctx, call, client.Client{Manifest: manifest}, false)
		if err != nil {
			return failure(call, err)
		}
		show(call, res)
		return contract.Outcome{Data: res}
	}
}

// write asks before it replaces or changes a file, and describes the pending effect of a dry run.
func write(work job) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		api, force, dry := client.Client{Manifest: manifest}, on(call, "force"), on(call, "dry-run")
		res, err := work(ctx, call, api, force)
		var overwrite *client.OverwriteRequiredError
		if errors.As(err, &overwrite) && !dry && !force {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, overwrite.Path)
			if !confirmed {
				return denied
			}
			res, err = work(ctx, call, api, true)
		}
		if err != nil {
			return failure(call, err)
		}
		data, err := object(res)
		if err != nil {
			return failure(call, err)
		}
		path, text := data["output"], "sqlite.text.wrote"
		replaces := string(data["overwrite"]) == "true"
		if path == nil {
			path, text = data["database"], "sqlite.text.changed"
		}
		answer := fields{}
		for key, value := range data {
			answer[key] = value
		}
		delete(answer, "overwrite")
		if dry {
			text += "_plan"
			delete(answer, "bytes_written")
			answer["dry_run"] = true
			if string(data["created_database"]) == "true" {
				answer["pending_checks"] = provider.PendingWrite(call.Printer, false)
			} else if data["output"] != nil {
				answer["overwrite"], answer["pending_checks"] = replaces, provider.PendingWrite(call.Printer, replaces)
			} else {
				answer["pending_checks"] = []provider.PendingCheck{{ID: "database.write", Message: call.Printer.T("sqlite.pending.write")}}
			}
		}
		var shown string
		if err := json.Unmarshal(path, &shown); err != nil {
			return failure(call, err)
		}
		provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(shown)}))
		return contract.Outcome{Data: answer}
	}
}

func object(value any) (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var data map[string]json.RawMessage
	return data, json.Unmarshal(raw, &data)
}
