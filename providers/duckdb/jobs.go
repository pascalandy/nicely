package duckdb

import (
	"context"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func query(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Query(ctx, call, call.Args[0], call.Args[1], call.Lists["file"])
}

func schema(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Schema(ctx, call, call.Args[0], call.Flags["like"])
}

func tables(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Tables(ctx, call, call.Args[0])
}

func indexes(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Indexes(ctx, call, call.Args[0], call.Flags["like"])
}

func manual(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Manual(ctx, call, call.Args[0])
}

func target(call provider.Call, output string, force bool) client.Target {
	return client.Target{Output: output, DryRun: on(call, "dry-run"), Force: force}
}

func change(call provider.Call, force bool) client.Change {
	return client.Change{DB: call.Args[0], DryRun: on(call, "dry-run"), Force: force}
}

func format(call provider.Call) string {
	if f := call.Flags["format"]; f != "" {
		return f
	}
	return "csv"
}

func export(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Export(ctx, call, client.Export{
		Target: target(call, call.Args[2], force), DB: call.Args[0], SQL: call.Args[1], Files: call.Lists["file"],
		Format: format(call), NoHeader: on(call, "no-header"), Null: call.Flags["null"],
	})
}

func build(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Build(ctx, call, client.Script{File: call.Args[0]}, target(call, call.Args[1], force))
}

func dump(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Dump(ctx, call, call.Args[0], call.Flags["like"], target(call, call.Args[1], force))
}

func execute(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Execute(ctx, call, change(call, force), client.Script{SQL: call.Flags["sql"], File: call.Flags["script"]})
}

func importRows(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Import(ctx, call, client.Import{Change: change(call, true), Input: call.Args[1], Table: call.Args[2], Format: format(call)})
}
