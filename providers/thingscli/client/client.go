// Package client backs up a Things database and queries the copy with things-cli.
package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Format, Content string
	Count           int
	Items           []map[string]any
}

func fail(c provider.Call, code contract.Code, key string) *contract.Outcome {
	o := provider.Fail(c, code, "thingscli.error."+key, "thingscli.hint."+key, nil)
	return &o
}

func snapshot(c provider.Call, path string, j *journal) *contract.Outcome {
	if err := platform.CheckRegularInput(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fail(c, "THINGSCLI_MISSING", "missing")
		}
		return fail(c, "THINGSCLI_READ", "read")
	}
	f, err := os.Open(path)
	if err != nil {
		return fail(c, "THINGSCLI_READ", "read")
	}
	defer func() { _ = f.Close() }()
	var h [100]byte
	_, err = f.ReadAt(h[:], 0)
	info, statErr := f.Stat()
	page := int64(binary.BigEndian.Uint16(h[16:]))
	if page == 1 {
		page = 65536
	}
	if err != nil || statErr != nil || string(h[:16]) != "SQLite format 3\x00" || page < 512 || page&(page-1) != 0 || info.Size()%page != 0 {
		return fail(c, "THINGSCLI_INVALID", "invalid")
	}
	// A passive checkpoint can backfill the smaller header while a reader
	// still pins the old file length. A first-commit shrink may leave no
	// record of that length. Check the full page at the indexed checkpoint.
	pages := binary.BigEndian.Uint32(h[28:])
	if j == nil || page*int64(pages) == info.Size() {
		return nil
	}
	if info.Size() > page*int64(pages) && int64(len(j.backfilled)) == page {
		first := make([]byte, page)
		if _, err := f.ReadAt(first, 0); err == nil && bytes.Equal(first, j.backfilled) {
			return nil
		}
	}
	if j.shrinkTo != pages || j.shrinkFrom <= pages || int64(j.pageSize) != page || page*int64(j.shrinkFrom) != info.Size() {
		return fail(c, "THINGSCLI_INVALID", "invalid")
	}
	return nil
}

const checkSQL = "PRAGMA integrity_check; SELECT count(*) FROM sqlite_schema WHERE type='table' AND name IN ('TMTask','TMArea','TMTag','TMTaskTag','TMChecklistItem');"

func integrity(ctx context.Context, c provider.Call, p wrap.Program, path string) *contract.Outcome {
	p.Args = []string{"-batch", "-readonly", "-init", "/dev/null", platform.FileArg(path), checkSQL}
	r, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return problem
	}
	if r.Exit != 0 {
		return failure(c, r)
	}
	lines := strings.Split(strings.TrimSpace(string(r.Stdout)), "\n")
	if len(lines) != 2 || lines[0] != "ok" {
		return fail(c, "THINGSCLI_INVALID", "invalid")
	}
	if lines[1] != "5" {
		return fail(c, "THINGSCLI_SCHEMA", "schema")
	}
	return nil
}

func filters(ctx context.Context, c provider.Call, sql wrap.Program, path string) *contract.Outcome {
	for _, filter := range []struct {
		key, table string
		code       contract.Code
	}{
		{"project", "TMTask WHERE type=1 AND", "THINGSCLI_PROJECT"},
		{"area", "TMArea WHERE", "THINGSCLI_AREA"},
	} {
		id, ok := c.Flags[filter.key]
		if !ok {
			continue
		}
		// Encode caller text as a hex literal, independent of the ID format.
		query := fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s uuid=CAST(X'%x' AS TEXT));", filter.table, id)
		sql.Args = []string{"-batch", "-readonly", "-init", "/dev/null", platform.FileArg(path), query}
		r, issue := wrap.Exec(ctx, c, sql)
		if issue != nil {
			return issue
		}
		if r.Exit != 0 {
			return failure(c, r)
		}
		switch strings.TrimSpace(string(r.Stdout)) {
		case "1":
		case "0":
			return fail(c, filter.code, filter.key)
		default:
			return fail(c, contract.Runtime, "runtime")
		}
	}
	return nil
}

func arguments(c provider.Call, view string) ([]string, *contract.Outcome) {
	var args []string
	if c.Flags["recursive"] == "true" || c.Flags["only-projects"] == "true" {
		args = append(args, "--recursive")
	}
	if c.Flags["only-projects"] == "true" {
		args = append(args, "--only-projects")
	}
	for _, k := range []string{"project", "area", "tag"} {
		v, ok := c.Flags[k]
		if !ok {
			continue
		}
		if k == "tag" {
			if strings.TrimSpace(v) == "" {
				return nil, fail(c, contract.UsageInvalid, "blank")
			}
			args = append(args, "--filtertag="+v)
		} else {
			args = append(args, "--filter-"+k+"="+v)
		}
	}
	args = append(args, view)
	if view == "search" {
		if len(c.Args) < 2 || strings.TrimSpace(c.Args[1]) == "" {
			return nil, fail(c, contract.UsageInvalid, "query")
		}
		args = append(args, "--", c.Args[1])
	}
	return args, nil
}

func Read(ctx context.Context, c provider.Call, manifest []byte) (Result, *contract.Outcome) {
	var result Result
	format, set := c.Flags["format"]
	if !set {
		format = "json"
	}
	switch format {
	case "json", "csv", "opml", "gantt":
	default:
		return result, fail(c, contract.UsageInvalid, "format")
	}
	view := strings.TrimPrefix(c.Path, "thingscli ")
	args, problem := arguments(c, view)
	if problem != nil {
		return result, problem
	}
	if problem = snapshot(c, c.Args[0], nil); problem != nil {
		return result, problem
	}
	cli := wrap.Program{Name: "things-cli", Manifest: manifest, OutputLimit: 16 << 20}
	if _, problem = wrap.Check(ctx, c, cli); problem != nil {
		return result, problem
	}
	sql := wrap.Program{Name: "sqlite3", Manifest: manifest}
	if _, problem = wrap.Check(ctx, c, sql); problem != nil {
		return result, problem
	}
	dir, err := os.MkdirTemp("", "thingscli-")
	if err != nil {
		return result, fail(c, contract.Runtime, "runtime")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path, problem := backup(ctx, c, sql, dir)
	if problem != nil {
		return result, problem
	}
	if problem = filters(ctx, c, sql, path); problem != nil {
		return result, problem
	}
	// things.py interpolates the path into a SQLite URI. createdtoday reads only THINGSDB.
	encoded := (&url.URL{Path: platform.FileArg(path)}).EscapedPath()
	cli.Env = map[string]string{"THINGSDB": "/dev/null", "_ARGCOMPLETE": "", "PYTHONUTF8": "1"}
	if view == "createdtoday" {
		cli.Env["THINGSDB"] = encoded
	}
	for _, mode := range []string{"json", format} {
		cli.Args = append([]string{"--database", encoded, "--" + mode}, args...)
		r, issue := wrap.Exec(ctx, c, cli)
		if issue != nil {
			return result, issue
		}
		if r.Exit != 0 {
			return result, failure(c, r)
		}
		if !result.decode(mode, r.Stdout, view) {
			return result, fail(c, contract.Runtime, "runtime")
		}
		if mode == format {
			break
		}
	}
	return result, nil
}
