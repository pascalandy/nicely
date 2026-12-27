package client

import (
	"context"

	"github.com/pascalandy/nicely/sdk/provider"
)

type Request struct {
	Call     provider.Call
	Manifest []byte
}

type Job func(context.Context, Request) (Result, error)

func Query(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "query")
}

func Execute(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "execute")
}

func Memory(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "memory")
}

func Save(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "save")
}

func Insert(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "insert")
}

func Upsert(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "upsert")
}

func InsertFiles(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "insert-files")
}

func Bulk(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "bulk")
}

func Rows(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "rows")
}

func Tables(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "tables")
}

func Views(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "views")
}

func Schema(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "schema")
}

func Indexes(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "indexes")
}

func Triggers(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "triggers")
}

func AnalyzeTables(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "analyze-tables")
}

func CreateDatabase(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "create-database")
}

func CreateTable(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "create-table")
}

func CreateView(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "create-view")
}

func CreateIndex(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "create-index")
}

func Transform(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "transform")
}

func Extract(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "extract")
}

func AddColumn(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "add-column")
}

func AddForeignKey(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "add-foreign-key")
}

func AddForeignKeys(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "add-foreign-keys")
}

func IndexForeignKeys(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "index-foreign-keys")
}

func RenameTable(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "rename-table")
}

func Duplicate(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "duplicate")
}

func DropTable(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "drop-table")
}

func DropView(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "drop-view")
}

func DropIndex(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "drop-index")
}

func EnableFts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "enable-fts")
}

func PopulateFts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "populate-fts")
}

func RebuildFts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "rebuild-fts")
}

func DisableFts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "disable-fts")
}

func Search(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "search")
}

func EnableCounts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "enable-counts")
}

func ResetCounts(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "reset-counts")
}

func Optimize(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "optimize")
}

func Analyze(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "analyze")
}

func Vacuum(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "vacuum")
}

func EnableWal(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "enable-wal")
}

func DisableWal(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "disable-wal")
}

func Dump(ctx context.Context, r Request) (Result, error) {
	return r.run(ctx, "dump")
}
