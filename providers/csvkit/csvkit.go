// Package csvkit provides local tabular data operations.
package csvkit

import (
	"context"
	"embed"
	"encoding/json"
	"hash/crc32"
	"strings"

	"github.com/pascalandy/nicely/providers/csvkit/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	req, problem := client.Prepare(ctx, call, manifest)
	if problem != nil {
		return *problem
	}
	path := req.Values["output"]
	dry := call.Flags["dry-run"] == "true"
	ctx, out, overwrite, problem := req.Destination(ctx, call, call.Flags["force"] == "true")
	if path != "" {
		if problem != nil {
			return *problem
		}
		if overwrite && !out.Replace {
			if dry {
				call.Mode = contract.NonInteractive
			}
			ok, denied := provider.ConfirmOverwrite(ctx, call, path)
			if !ok {
				return denied
			}
			out.Replace = true
		}
	}
	params := fields{"Path": provider.Display(path)}
	var data fields
	if call.Path == "csvkit create" || call.Path == "csvkit insert" {
		db, n, failure := req.Database(ctx, call, out, dry)
		if failure != nil {
			return *failure
		}
		data = fields{"output": path, "bytes_written": n, "tables": db.Tables, "rows": db.Rows, "text_columns": db.TextColumns}
	} else {
		result, failure := req.Read(ctx, call)
		if failure != nil {
			return *failure
		}
		if call.Path == "csvkit check" || call.Path == "csvkit length" || call.Path == "csvkit empty" {
			for _, issue := range req.Diagnostics {
				provider.PrintLine(call, call.Printer.T("csvkit.issue", fields{"Line": issue.Line, "Message": provider.Display(issue.Message)}))
			}
			if len(req.Diagnostics) == 0 {
				provider.PrintLine(call, call.Printer.T("csvkit.passed", nil))
			}
			return contract.Outcome{Data: fields{"passed": len(req.Diagnostics) == 0, "diagnostics": req.Diagnostics, "issues": len(req.Diagnostics)}}
		}
		data = fields{"output": result, "bytes": len(result), "crc32": int64(crc32.ChecksumIEEE([]byte(result)))}
		if call.Path == "csvkit workbook" {
			var sheets []client.Sheet
			if err := json.Unmarshal([]byte(result), &sheets); err != nil {
				return *client.Runtime(call)
			}
			data["sheets"] = sheets
		}
		if path != "" && !dry {
			if _, failure = client.Publish(ctx, call, out, []byte(result)); failure != nil {
				return *failure
			}
			data["output"] = path
			if call.Path == "csvkit workbook" {
				data["sheets"] = []client.Sheet{}
			}
		} else if !dry {
			provider.PrintLine(call, call.Printer.T("csvkit.result", fields{"Result": strings.TrimSuffix(result, "\n")}))
		}
	}
	if dry {
		key := "csvkit.plan"
		if path == "" {
			key = "csvkit.inline_plan"
		}
		provider.PrintLine(call, call.Printer.T(key, params))
		pending := provider.PendingWrite(call.Printer, overwrite)
		if path == "" {
			pending = []provider.PendingCheck{}
		}
		return contract.Outcome{Data: fields{"dry_run": true, "output": path, "overwrite": overwrite, "pending_checks": pending}}
	}
	if path != "" {
		provider.PrintLine(call, call.Printer.T("csvkit.done", params))
	}
	return contract.Outcome{Data: data}
}

func handlers() map[string]provider.Handler {
	h := map[string]provider.Handler{}
	for path := range client.Operations {
		h[path] = handle
	}
	return h
}

type fields = map[string]any
