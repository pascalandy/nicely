// Package sqliteutils exposes local SQLite operations through sqlite-utils.
package sqliteutils

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/sqliteutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"sqliteutils query":              handler(client.Query),
	"sqliteutils execute":            handler(client.Execute),
	"sqliteutils memory":             handler(client.Memory),
	"sqliteutils save":               handler(client.Save),
	"sqliteutils insert":             handler(client.Insert),
	"sqliteutils upsert":             handler(client.Upsert),
	"sqliteutils insert-files":       handler(client.InsertFiles),
	"sqliteutils bulk":               handler(client.Bulk),
	"sqliteutils rows":               handler(client.Rows),
	"sqliteutils tables":             handler(client.Tables),
	"sqliteutils views":              handler(client.Views),
	"sqliteutils schema":             handler(client.Schema),
	"sqliteutils indexes":            handler(client.Indexes),
	"sqliteutils triggers":           handler(client.Triggers),
	"sqliteutils analyze-tables":     handler(client.AnalyzeTables),
	"sqliteutils create-database":    handler(client.CreateDatabase),
	"sqliteutils create-table":       handler(client.CreateTable),
	"sqliteutils create-view":        handler(client.CreateView),
	"sqliteutils create-index":       handler(client.CreateIndex),
	"sqliteutils transform":          handler(client.Transform),
	"sqliteutils extract":            handler(client.Extract),
	"sqliteutils add-column":         handler(client.AddColumn),
	"sqliteutils add-foreign-key":    handler(client.AddForeignKey),
	"sqliteutils add-foreign-keys":   handler(client.AddForeignKeys),
	"sqliteutils index-foreign-keys": handler(client.IndexForeignKeys),
	"sqliteutils rename-table":       handler(client.RenameTable),
	"sqliteutils duplicate":          handler(client.Duplicate),
	"sqliteutils drop-table":         handler(client.DropTable),
	"sqliteutils drop-view":          handler(client.DropView),
	"sqliteutils drop-index":         handler(client.DropIndex),
	"sqliteutils enable-fts":         handler(client.EnableFts),
	"sqliteutils populate-fts":       handler(client.PopulateFts),
	"sqliteutils rebuild-fts":        handler(client.RebuildFts),
	"sqliteutils disable-fts":        handler(client.DisableFts),
	"sqliteutils search":             handler(client.Search),
	"sqliteutils enable-counts":      handler(client.EnableCounts),
	"sqliteutils reset-counts":       handler(client.ResetCounts),
	"sqliteutils optimize":           handler(client.Optimize),
	"sqliteutils analyze":            handler(client.Analyze),
	"sqliteutils vacuum":             handler(client.Vacuum),
	"sqliteutils enable-wal":         handler(client.EnableWal),
	"sqliteutils disable-wal":        handler(client.DisableWal),
	"sqliteutils dump":               handler(client.Dump),
}}

func handler(job client.Job) provider.Handler {
	return func(ctx context.Context, c provider.Call) contract.Outcome {
		r, err := job(ctx, client.Request{Call: c, Manifest: manifest})
		if err != nil {
			var stop *client.Failure
			var refused client.Refusal
			if errors.As(err, &stop) {
				return stop.Outcome
			}
			if errors.As(err, &refused) {
				key := "sqliteutils." + string(refused)
				return provider.Fail(c, contract.Code("SQLITEUTILS_"+string(refused)), key, key+".hint", map[string]any{"Detail": provider.Display(r.Detail)})
			}
			return provider.Fail(c, contract.Runtime, "sqliteutils.runtime", "sqliteutils.runtime.hint", nil)
		}
		data := map[string]any{"path": c.Args[0]}
		for k, v := range r.Metrics {
			data[k] = v
		}
		vars := map[string]any{"Path": provider.Display(c.Args[0]), "Size": c.Printer.Size(r.Size)}
		if r.Write {
			if r.Schema != nil {
				data["columns"] = r.Schema
			}
			data["size"] = r.Size
			data["overwrite"] = r.Replace
			key := "sqliteutils.done"
			if c.Flags["dry-run"] == "true" {
				key = "sqliteutils.plan"
				data["dry_run"] = true
				data["pending_checks"] = provider.PendingWrite(c.Printer, r.Replace)
			}
			provider.PrintLine(c, c.Printer.T(key, vars))
			if n := r.Metrics["search_indexes_rebuilt"]; n > 0 {
				provider.PrintLine(c, c.Printer.T("sqliteutils.rebuilt", map[string]any{"Total": n}))
			}
		} else {
			if r.Rows != nil {
				data["columns"] = r.Columns
			}
			if r.Rows != nil && (c.Flags["format"] == "" || c.Flags["format"] == "json") {
				data["rows"] = r.Rows
			} else {
				data["result"] = r.Text
			}
			data["count"] = r.Count
			provider.PrintLine(c, c.Printer.T("sqliteutils.read", vars))
			provider.PrintLine(c, strings.TrimSuffix(r.Text, "\n"))
		}

		return contract.Outcome{Data: data}
	}
}
