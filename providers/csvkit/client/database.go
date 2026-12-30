package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func (r Request) Destination(ctx context.Context, call provider.Call, force bool) (context.Context, platform.FileOutput, bool, *contract.Outcome) {
	path := r.Values["output"]
	out := platform.FileOutput{Path: path, Replace: force}
	if path == "" {
		return ctx, out, false, nil
	}
	for _, k := range []string{"input", "other", "list", "schema"} {
		if platform.CheckDistinctPaths(r.Values[k], path) != nil {
			return ctx, out, false, invalid(call)
		}
	}
	err := out.Check()
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return ctx, out, false, invalid(call)
	}
	overwrite := errors.Is(err, fs.ErrExist)
	if !overwrite {
		_, err = os.Lstat(path)
		overwrite = err == nil
	}
	ctx, err = platform.PrepareOutputs(ctx, []string{path})
	if err != nil {
		return ctx, out, false, invalid(call)
	}
	return ctx, out, overwrite, nil
}

// Resolve symlinks before cleaning parent components. Encode SQLite URI characters
// only after resolving the complete physical path, including the working directory.
func readURI(path string) (string, error) {
	physical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(physical)
	if err != nil {
		return "", err
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := os.Stat(absolute + suffix)
		if err == nil && info.Size() > 0 || err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", fs.ErrInvalid
		}
	}
	f, err := os.Open(absolute)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if err = verifyDatabase(f); err != nil {
		return "", err
	}
	return sqliteURI(absolute) + "?mode=ro&immutable=1&uri=true", nil
}

func sqliteURI(path string) string {
	u := url.URL{Scheme: "file", Path: path}
	return "sqlite:///file:" + u.EscapedPath()
}

func (r *Request) prepareExport(ctx context.Context, call provider.Call) *contract.Outcome {
	uri, err := readURI(r.Values["input"])
	if err != nil {
		return failure(call, CodeDatabase)
	}
	p := wrap.Program{
		Name:        "sql2csv",
		Manifest:    r.Program.Manifest,
		Timeout:     r.Program.Timeout,
		OutputLimit: r.Program.OutputLimit,
		Env:         r.Program.Env,
		Args:        []string{"--db", uri, "--query", "PRAGMA integrity_check"},
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return problem
	}
	records, err := csv.NewReader(bytes.NewReader(end.Stdout)).ReadAll()
	if end.Exit != 0 || err != nil || len(records) != 2 || len(records[0]) != 1 || len(records[1]) != 1 || !strings.EqualFold(records[1][0], "ok") {
		return failure(call, CodeDatabase)
	}
	r.Values["db"] = uri
	return nil
}

type Database struct{ Rows, Tables, TextColumns int }

// Build and inspect the same private database for a dry run and a publication.
func (r Request) Database(ctx context.Context, call provider.Call, out platform.FileOutput, dry bool) (Database, int64, *contract.Outcome) {
	var result Database
	dir, err := os.MkdirTemp("", "csvkit-db-")
	if err != nil {
		return result, 0, Runtime(call)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "result.db")
	r.Values["db"] = sqliteURI(path) + "?uri=true"
	if _, problem := r.execute(ctx, call); problem != nil {
		return result, 0, problem
	}
	uri, err := readURI(path)
	if err != nil {
		return result, 0, Runtime(call)
	}
	query := "SELECT count(*), (SELECT count(*) FROM sqlite_master WHERE type='table'), (SELECT count(*) FROM pragma_table_info('data') WHERE type LIKE 'VARCHAR%') FROM data"
	p := wrap.Program{Name: "sql2csv", Manifest: r.Program.Manifest, Timeout: r.Program.Timeout, Env: r.Program.Env, Args: []string{"--db", uri, "--query", query}}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return result, 0, problem
	}
	records, err := csv.NewReader(bytes.NewReader(end.Stdout)).ReadAll()
	if end.Exit != 0 || err != nil || len(records) != 2 || len(records[1]) != 3 {
		return result, 0, Runtime(call)
	}
	for i, field := range []*int{&result.Rows, &result.Tables, &result.TextColumns} {
		*field, err = strconv.Atoi(records[1][i])
		if err != nil || *field < 0 {
			return result, 0, Runtime(call)
		}
	}
	if result.Tables != 1 || call.Path == "csvkit insert" && result.Rows != r.Rows || call.Path == "csvkit create" && result.Rows != 0 {
		return result, 0, Runtime(call)
	}
	if dry {
		return result, 0, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return result, 0, Runtime(call)
	}
	n, problem := Publish(ctx, call, out, data)
	return result, n, problem
}

// Publish verifies every byte against the validated result before the rename.
func Publish(ctx context.Context, call provider.Call, out platform.FileOutput, data []byte) (int64, *contract.Outcome) {
	n, err := out.PublishContext(ctx, func(stage string) error { return os.WriteFile(stage, data, 0o600) }, func(src io.Reader) error {
		got, err := io.ReadAll(src)
		if err != nil || !bytes.Equal(data, got) {
			return fs.ErrInvalid
		}
		return nil
	})
	return n, publicationError(call, err)
}

func publicationError(call provider.Call, err error) *contract.Outcome {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		p := provider.Fail(call, contract.ConfirmationRequired, "csvkit.occupied", "csvkit.replace", nil)
		return &p
	case errors.Is(err, platform.ErrOutputChanged):
		return failure(call, CodeOutputConflict)
	default:
		return Runtime(call)
	}
}

func verifyDatabase(src io.Reader) error {
	var h [100]byte
	if _, err := io.ReadFull(src, h[:]); err != nil || string(h[:16]) != "SQLite format 3\x00" {
		return fs.ErrInvalid
	}
	page := int64(binary.BigEndian.Uint16(h[16:]))
	if page == 1 {
		page = 65536
	}
	pages := int64(binary.BigEndian.Uint32(h[28:]))
	n, err := io.Copy(io.Discard, src)
	if err != nil || page < 512 || page > 65536 || page&(page-1) != 0 || pages < 1 || n+100 != pages*page {
		return fs.ErrInvalid
	}
	return nil
}
