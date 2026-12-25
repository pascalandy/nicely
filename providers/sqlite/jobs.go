package sqlite

import (
	"context"
	"strconv"

	"github.com/pascalandy/nicely/providers/sqlite/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func query(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	params, err := client.Params(call.Lists["param"])
	if err != nil {
		return nil, err
	}
	return api.Query(ctx, call, call.Args[0], call.Args[1], params)
}

func explain(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Explain(ctx, call, call.Args[0], call.Args[1])
}

func advise(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Advise(ctx, call, call.Args[0], call.Args[1])
}

func schema(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	r := client.SchemaRequest{Like: call.Flags["like"], Indent: on(call, "indent"), Statistics: on(call, "statistics")}
	return api.Schema(ctx, call, call.Args[0], r)
}

func tables(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Tables(ctx, call, call.Args[0])
}

func indexes(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Indexes(ctx, call, call.Args[0])
}

func info(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	res, err := api.Info(ctx, call, call.Args[0])
	data := fields{"encoding": res.Encoding}
	for key, value := range res.Numbers {
		data[key] = value
	}
	return data, err
}

func usage(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	res, err := api.Usage(ctx, call, call.Args[0])
	data := fields{"objects": res.Objects}
	for key, value := range res.Numbers {
		data[key] = value
	}
	return data, err
}

func check(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Check(ctx, call, call.Args[0])
}

func lint(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.Lint(ctx, call, call.Args[0])
}

func hash(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	bits := 256
	if raw := call.Flags["bits"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return nil, &client.InvalidError{Hint: "bits", Detail: "bad --bits"}
		}
		bits = n
	}
	return api.Hash(ctx, call, call.Args[0], call.Flags["table"], bits, on(call, "schema"))
}

func archiveList(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	return api.ListArchive(ctx, call, call.Args[0])
}

func target(call provider.Call, output string, force bool) client.Target {
	return client.Target{Output: output, DryRun: on(call, "dry-run"), Force: force}
}

func change(call provider.Call, force bool) client.Change {
	return client.Change{DB: call.Args[0], DryRun: on(call, "dry-run"), Force: force}
}

func script(call provider.Call) client.Script {
	return client.Script{SQL: call.Flags["sql"], File: call.Flags["script"]}
}

func export(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	params, err := client.Params(call.Lists["param"])
	if err != nil {
		return nil, err
	}
	format := call.Flags["format"]
	if format == "" {
		format = "csv"
	}
	return api.Export(ctx, call, client.Export{
		Target: target(call, call.Args[2], force), DB: call.Args[0], SQL: call.Args[1],
		Format: format, NoHeader: on(call, "no-header"), Params: params,
	})
}

func build(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Build(ctx, call, call.Args[0], target(call, call.Args[1], force))
}

func dump(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Dump(ctx, call, call.Args[0], call.Flags["table"], target(call, call.Args[1], force))
}

func recoverRows(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Recover(ctx, call, call.Args[0], target(call, call.Args[1], force))
}

func backup(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Backup(ctx, call, call.Args[0], target(call, call.Args[1], force))
}

func clone(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Clone(ctx, call, call.Args[0], target(call, call.Args[1], force))
}

func hexdump(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Hexdump(ctx, call, call.Args[0], target(call, call.Args[1], force))
}

func changeset(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Changeset(ctx, call, call.Args[0], script(call), on(call, "patchset"), target(call, call.Args[1], force))
}

func archiveCreate(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.CreateArchive(ctx, call, call.Args[1:], target(call, call.Args[0], force))
}

func archiveExtract(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.ExtractArchive(ctx, call, call.Args[0], call.Args[1], target(call, call.Args[2], force))
}

func execute(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Execute(ctx, call, change(call, force), script(call), on(call, "no-transaction"))
}

func restore(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	res, err := api.Restore(ctx, call, change(call, force), call.Args[1])
	return fields{"database": res.Database, "objects": res.Changes}, err
}

func importRows(ctx context.Context, call provider.Call, api client.Client, _ bool) (any, error) {
	r := client.Import{Change: change(call, true), Input: call.Args[1], Table: call.Args[2], Tabs: call.Flags["format"] == "tabs"}
	if raw := call.Flags["skip"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return nil, &client.InvalidError{Hint: "skip", Detail: "bad --skip"}
		}
		r.Skip = n
	}
	res, err := api.Import(ctx, call, r)
	return fields{"database": res.Database, "table": res.Table, "rows": res.Rows, "created_database": res.Created}, err
}

func archiveAdd(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return archived(ctx, call, api, client.ArchiveChange{Change: change(call, force), Names: call.Args[1:], ChangedOnly: on(call, "changed-only")})
}

func archiveRemove(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return archived(ctx, call, api, client.ArchiveChange{Change: change(call, force), Names: call.Args[1:], Remove: true})
}

func archived(ctx context.Context, call provider.Call, api client.Client, r client.ArchiveChange) (any, error) {
	res, err := api.ChangeArchive(ctx, call, r)
	return fields{"database": res.Database, "count": res.Changes, "changed_only": r.ChangedOnly}, err
}
