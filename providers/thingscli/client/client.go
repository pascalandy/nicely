// Package client checks a standalone snapshot and queries it with things-cli.
package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Format, Content string
	Count           int
}

func fail(c provider.Call, code contract.Code, key string) *contract.Outcome {
	o := provider.Fail(c, code, "thingscli.error."+key, "thingscli.hint."+key, nil)
	return &o
}

func snapshot(c provider.Call, path string) *contract.Outcome {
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
	if err != nil || statErr != nil || string(h[:16]) != "SQLite format 3\x00" || page*int64(binary.BigEndian.Uint32(h[28:])) != info.Size() {
		return fail(c, "THINGSCLI_INVALID", "invalid")
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, fs.ErrNotExist) || h[18] == 2 || h[19] == 2 {
			return fail(c, "THINGSCLI_WAL", "wal")
		}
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
		// See the sqlite3 integrity_check experiment in intake.toml.
		if bytes.Contains(r.Stderr, []byte("database disk image is malformed")) {
			return fail(c, "THINGSCLI_INVALID", "invalid")
		}
		o := r.Failed()
		return &o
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

var uuid = regexp.MustCompile("^[a-zA-Z0-9]{22}$")

func arguments(c provider.Call, view string) ([]string, *contract.Outcome) {
	var args []string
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
			if !uuid.MatchString(v) {
				return nil, fail(c, contract.UsageInvalid, k)
			}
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
	path := c.Args[0]
	if strings.HasPrefix(path, "file:") {
		path = "./" + path
	}
	if problem = snapshot(c, path); problem != nil {
		return result, problem
	}
	// things.py interpolates the path into a SQLite URI. createdtoday reads only THINGSDB.
	encoded := (&url.URL{Path: platform.FileArg(path)}).EscapedPath()
	cli := wrap.Program{Name: "things-cli", Manifest: manifest, Env: map[string]string{"THINGSDB": encoded, "_ARGCOMPLETE": "", "PYTHONUTF8": "1"}, OutputLimit: 16 << 20}
	if view != "createdtoday" {
		cli.Env["THINGSDB"] = "/dev/null"
	}
	if _, problem = wrap.Check(ctx, c, cli); problem != nil {
		return result, problem
	}
	if problem = integrity(ctx, c, wrap.Program{Name: "sqlite3", Manifest: manifest}, path); problem != nil {
		return result, problem
	}
	for _, mode := range []string{"json", format} {
		cli.Args = append([]string{"--database", encoded, "--" + mode}, args...)
		r, issue := wrap.Exec(ctx, c, cli)
		if issue != nil {
			return result, issue
		}
		if r.Exit != 0 {
			// sources/help.txt records the invalid tag exception from things.py 1.1.0.
			if bytes.Contains(r.Stderr, []byte("ValueError: Unrecognized tag type:")) {
				return result, fail(c, "THINGSCLI_TAG", "tag")
			}
			o := r.Failed()
			return result, &o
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
