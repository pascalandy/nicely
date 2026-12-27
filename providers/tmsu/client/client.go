// Package client confines TMSU operations to the current folder's database.
package client

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	Invalid contract.Code = "TMSU_INVALID"
	Exists  contract.Code = "TMSU_EXISTS"
)

// Request holds a checked invocation, including its confirmation policy.
type Request struct {
	Action, Database string
	Write, Confirm   bool
	program          wrap.Program
}

func refuse(call provider.Call, code contract.Code) *contract.Outcome {
	msg, hint := "tmsu.invalid", "tmsu.hint"
	if code == Exists {
		msg, hint = "tmsu.exists", "tmsu.choose"
	}
	if code == contract.Runtime {
		msg, hint = "tmsu.runtime", "tmsu.inspect"
	}
	out := provider.Fail(call, code, msg, hint, nil)
	return &out
}

func directory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Prepare checks prerequisites and operands without opening TMSU for writes.
func Prepare(ctx context.Context, c provider.Call, manifest []byte) (Request, *contract.Outcome) {
	r := Request{
		Action: strings.TrimPrefix(c.Path, "tmsu "), Database: ".tmsu/db",
		program: wrap.Program{Name: "tmsu", Manifest: manifest, Timeout: 25 * time.Second, Env: map[string]string{"LC_ALL": "C", "TMSU_DB": ""}},
	}
	if _, problem := wrap.Check(ctx, c, r.program); problem != nil {
		return r, problem
	}
	args := append([]string{}, c.Args...)
	if r.Action == "init" {
		if !directory(args[0]) {
			return r, refuse(c, Invalid)
		}
		r.Database = args[0] + "/.tmsu/db"
		if _, err := os.Lstat(args[0] + "/.tmsu"); err == nil {
			return r, refuse(c, Exists)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return r, refuse(c, Invalid)
		}
		r.Write = true
		r.program.Args = []string{"init", platform.FileArg(args[0])}
		return r, nil
	}
	parent, err := os.Lstat(".tmsu")
	if err != nil || !parent.IsDir() || !regular(r.Database) {
		return r, refuse(c, Invalid)
	}
	if !databaseHeader(r.Database) {
		return r, refuse(c, Invalid)
	}
	r.program.Args = []string{"-D", r.Database, r.Action}
	switch r.Action {
	case "tags", "tag", "untag":
		if platform.CheckRegularInput(args[0]) != nil {
			return r, refuse(c, Invalid)
		}
		args[0] = platform.FileArg(args[0])
	case "untagged":
		if !directory(args[0]) {
			return r, refuse(c, Invalid)
		}
		args[0] = platform.FileArg(args[0])
	}
	for _, v := range args {
		if strings.HasPrefix(v, "-") || strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n") {
			return r, refuse(c, Invalid)
		}
	}
	switch r.Action {
	case "tag", "copy", "imply":
		r.Write = true
	case "repair":
		r.Write = true
		r.Confirm = true
		// Without a search root TMSU only reports missing files.
		args = []string{"."}
	case "untag", "rename", "merge", "delete":
		r.Write = true
		r.Confirm = true
	case "tags":
		r.program.Args = append(r.program.Args, "-1", "--name=never")
	case "values":
		r.program.Args = append(r.program.Args, "-1")
	case "files":
		r.program.Args = append(r.program.Args, "-0")
	}
	r.program.Args = append(r.program.Args, args...)
	return r, nil
}

func regular(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && platform.CheckRegularInput(path) == nil
}

// Stderr fragments come from the failed calls in intake.toml.
var failures = []struct {
	fragment string
	code     contract.Code
}{
	{"no such tag", Invalid}, {"file is not tagged", Invalid}, {"already exists", Exists},
}

// Run returns a decoded report or the tool's mapped failure.
func (r Request) Run(ctx context.Context, c provider.Call) (Report, *contract.Outcome) {
	end, problem := wrap.Exec(ctx, c, r.program)
	if problem != nil {
		return Report{}, problem
	}
	if end.Exit != 0 {
		for _, f := range failures {
			if strings.Contains(string(end.Stderr), f.fragment) {
				return Report{}, refuse(c, f.code)
			}
		}
		out := end.Failed()
		return Report{}, &out
	}
	if r.Write && !regular(r.Database) {
		return Report{}, refuse(c, contract.Runtime)
	}
	report, ok := decode(r.Action, string(end.Stdout))
	if !ok {
		return Report{}, refuse(c, contract.Runtime)
	}
	if r.Action == "repair" {
		for _, line := range report.Items {
			if strings.HasSuffix(line, ": missing") {
				out := provider.Fail(c, contract.Runtime, "tmsu.unresolved", "tmsu.recheck", nil)
				return Report{}, &out
			}
		}
	}
	return report, nil
}

// Check for a truncated SQLite file without opening a write transaction during dry-run.
func databaseHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var header [100]byte
	if _, err = io.ReadFull(f, header[:]); err != nil || string(header[:16]) != "SQLite format 3\x00" {
		return false
	}
	size := int64(binary.BigEndian.Uint16(header[16:18]))
	if size == 1 {
		size = 65536
	}
	info, err := f.Stat()
	if err != nil || size < 512 || size&(size-1) != 0 || info.Size()%size != 0 {
		return false
	}
	pages := int64(binary.BigEndian.Uint32(header[28:32]))
	return binary.BigEndian.Uint32(header[24:28]) != binary.BigEndian.Uint32(header[92:96]) || pages*size <= info.Size()
}
