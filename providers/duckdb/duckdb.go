// Package duckdb provides local commands that query, change, load and export DuckDB databases and data files.
package duckdb

import (
	"context"
	"embed"
	"encoding/json"
	"errors"

	"github.com/pascalandy/nicely/providers/duckdb/client"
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

// Provider registers the duckdb commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"duckdb query": read(query), "duckdb schema": read(schema), "duckdb tables": read(tables), "duckdb indexes": read(indexes), "duckdb manual": read(manual),
	"duckdb export": write(export), "duckdb build": write(build), "duckdb dump": write(dump), "duckdb execute": write(execute), "duckdb import": write(importRows),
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
		return provider.Fail(call, refused.Code, "duckdb.error."+refused.Reason, "duckdb.hint."+refused.Reason, fields{"Detail": provider.Display(refused.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "duckdb.error.invalid", "duckdb.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "duckdb.error.runtime", "duckdb.hint.runtime", nil)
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
		return contract.Outcome{Data: res, Warnings: warnings(call, res)}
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
		path, text := data["output"], "duckdb.text.wrote"
		replaces := string(data["overwrite"]) == "true"
		if path == nil {
			path, text = data["database"], "duckdb.text.changed"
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
				answer["pending_checks"] = []provider.PendingCheck{{ID: "database.write", Message: call.Printer.T("duckdb.pending.write")}}
			}
		}
		var shown string
		if err := json.Unmarshal(path, &shown); err != nil {
			return failure(call, err)
		}
		provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(shown)}))
		return contract.Outcome{Data: answer, Warnings: warnings(call, res)}
	}
}

// warnings names each CSV file that duckdb does not read whole.
func warnings(call provider.Call, res any) []contract.Problem {
	var skips []client.Skip
	switch r := res.(type) {
	case client.Rows:
		skips = r.Skips
	case client.Exported:
		skips = r.Skips
	}
	var found []contract.Problem
	for _, s := range skips {
		reason := "csv_skipped"
		if s.Quote {
			reason = "csv_quote"
		}
		found = append(found, provider.Fail(call, client.CodeCSVSkipped, "duckdb.warning."+reason, "duckdb.hint."+reason, fields{"Path": provider.Display(s.Path), "Lines": s.Lines}).Errors...)
	}
	return found
}

func object(value any) (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var data map[string]json.RawMessage
	return data, json.Unmarshal(raw, &data)
}
