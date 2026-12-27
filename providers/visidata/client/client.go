// Package client runs VisiData on private copies of local data.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInvalid = errors.New("invalid sheet request")
	ErrResult  = errors.New("unexpected VisiData result")
)

type Request struct {
	Job, Input, Log, Format string
	Ascending               bool
	First                   int
	Row, Column             int
	Data                    []byte
	Rows                    [][]string
	Output                  platform.FileOutput
}

func read(path string, limit int64) ([]byte, error) {
	if path == "-" || platform.CheckRegularInput(path) != nil {
		return nil, ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrInvalid
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, ErrInvalid
	}
	return b, nil
}

func Prepare(ctx context.Context, call provider.Call, manifest []byte) (Request, error) {
	r := Request{Job: strings.TrimPrefix(call.Path, "visidata ")}
	if r.Job == "options" {
		return r, nil
	}
	r.Input = call.Args[0]
	data, err := read(r.Input, 900000)
	if err != nil {
		return r, err
	}
	r.Data = data
	if err := r.load(ctx, call, manifest); err != nil {
		return r, err
	}
	switch r.Job {
	case "cell":
		r.Column, err = strconv.Atoi(call.Args[1])
		if err != nil || r.Column < 0 || r.Column >= len(r.Rows[0]) {
			return r, ErrCoordinates
		}
		r.Row, err = strconv.Atoi(call.Args[2])
		if err != nil || r.Row < 0 || r.Row >= len(r.Rows)-1 {
			return r, ErrCoordinates
		}
	case "replay":
		if err := r.replay(call.Args[1]); err != nil {
			return r, err
		}
	case "export", "profile":
		r.Output = platform.FileOutput{Path: call.Args[1], Replace: call.Flags["force"] == "true"}
		if r.Output.Path == "-" || platform.CheckDistinctPaths(r.Input, r.Output.Path) != nil {
			return r, ErrDestination
		}
		if r.Job == "export" {
			r.Format = extension(r.Output.Path, "tsv")
			if binaryFormat(r.Format) {
				if _, err := localRows(ctx, call, manifest, r.Format, ""); err != nil {
					return r, err
				}
			}
			if r.Format == "sqlite" {
				if _, problem := wrap.Check(ctx, call, sqliteProgram(manifest)); problem != nil {
					return r, &Failure{*problem}
				}
			}
			if !r.canSave() {
				return r, ErrFormat
			}
		}
		return r, r.Output.Check()
	}
	return r, nil
}

func (r Request) expected() string {
	if r.Job == "cell" {
		return r.Rows[1+r.Row][r.Column] + "\n"
	}
	var b strings.Builder
	for _, row := range r.Rows {
		b.WriteString(strings.Join(row, "\t"))
		b.WriteByte('\n')
	}
	return b.String()
}

func (r Request) arguments(dir string) ([]string, error) {
	args := []string{"-N", "--motd-url=", "-b", "-of", "tsv", "--csv-skipinitialspace=False"}
	if r.Job != "options" {
		path := filepath.Join(dir, "input.csv")
		if err := os.WriteFile(path, r.Data, 0o600); err != nil {
			return nil, err
		}
		args = append(args, "-f", "csv", platform.FileArg(path))
	}
	switch r.Job {
	case "cell":
		args = append(args, fmt.Sprintf("+%d:%d", r.Column, r.Row), "-O", "-")
	case "profile":
		args = append(args, "--profile")
	case "export":
		args[4] = r.Format
		dest := "-"
		if r.Format != "tsv" {
			dest = filepath.Join(dir, "result."+r.Format)
		}
		args = append(args, "-o", dest)
	case "options", "replay":
		log := filepath.Join(dir, "commands.vdx")
		if err := os.WriteFile(log, []byte(r.Log+"\n"), 0o600); err != nil {
			return nil, err
		}
		if r.Job == "options" {
			args[4] = "json"
			args = append(args, "--preplay", "options-global")
		}
		args = append(args, "-p", log)
	}
	return args, nil
}

type Result struct {
	Options []map[string]json.RawMessage
	Value   string
	Rows    int
	Bytes   int64
}

func program(manifest []byte) wrap.Program {
	return wrap.Program{Name: "visidata", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"LC_ALL": "C.UTF-8", "PYTHONNOUSERSITE": "1", "PYTHONPATH": ""}}
}

func Check(ctx context.Context, call provider.Call, manifest []byte) *contract.Outcome {
	_, problem := wrap.Check(ctx, call, program(manifest))
	return problem
}

func Run(ctx context.Context, call provider.Call, manifest []byte, r Request) (Result, *contract.Outcome, error) {
	dir, err := os.MkdirTemp("", "ncly-visidata-")
	if err != nil {
		return Result{}, nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p := program(manifest)
	p.Args, err = r.arguments(dir)
	if err != nil {
		return Result{}, nil, err
	}
	ended, problem, err := execute(ctx, call, p, dir, r.Job == "profile")
	if problem != nil || err != nil {
		return Result{}, problem, err
	}
	if ended.Exit != 0 {
		out := ended.Failed()
		return Result{}, &out, nil
	}
	if r.Job == "options" {
		res, err := options(string(ended.Stdout))
		return res, nil, err
	}
	if r.Job == "export" && r.Format != "tsv" {
		data, err := os.ReadFile(filepath.Join(dir, "result."+r.Format))
		if err != nil || !r.verify(ctx, call, manifest, dir, data) {
			return Result{}, nil, ErrResult
		}
		ended.Stdout = data
	} else if string(ended.Stdout) != r.expected() {
		return Result{}, nil, ErrResult
	}
	if r.Job == "export" {
		if err := r.readBack(ctx, call, manifest, dir, ended.Stdout); err != nil {
			return Result{}, nil, err
		}
	}
	res := Result{Value: strings.TrimSuffix(string(ended.Stdout), "\n"), Rows: len(r.Rows) - 1}
	if r.Output.Path != "" {
		data := ended.Stdout
		if r.Job == "profile" {
			data, err = os.ReadFile(filepath.Join(dir, "vd.pyprof"))
			if err != nil || !validProfile(data) {
				return Result{}, nil, ErrResult
			}
		}
		res.Bytes, err = r.Output.Publish(func(path string) error { return os.WriteFile(path, data, 0o600) }, func(rd io.Reader) error {
			got, err := io.ReadAll(rd)
			if err != nil || !bytes.Equal(got, data) {
				return ErrResult
			}
			return nil
		})
	}
	return res, nil, err
}

// The provider runs one invocation per process. VisiData always writes vd.pyprof
// relative to its working directory. Restore it before resolving user output.
func execute(ctx context.Context, call provider.Call, p wrap.Program, dir string, profile bool) (wrap.Ended, *contract.Outcome, error) {
	if !profile {
		end, problem := wrap.Exec(ctx, call, p)
		return end, problem, nil
	}
	cwd, err := os.Open(".")
	if err != nil {
		return wrap.Ended{}, nil, err
	}
	defer func() { _ = cwd.Close() }()
	if err = os.Chdir(dir); err != nil {
		return wrap.Ended{}, nil, err
	}
	end, problem := wrap.Exec(ctx, call, p)
	return end, problem, cwd.Chdir()
}

func options(s string) (Result, error) {
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &rows) != nil || len(rows) == 0 {
		return Result{}, ErrResult
	}
	for _, row := range rows {
		var name, desc string
		if row["default"] == nil {
			row["default"] = json.RawMessage("null")
		}
		if json.Unmarshal(row["option"], &name) != nil || name == "" || json.Unmarshal(row["description"], &desc) != nil || row["global_value"] == nil {
			return Result{}, ErrResult
		}
	}
	return Result{Rows: len(rows), Value: strings.TrimSpace(s), Options: rows}, nil
}

var (
	ErrCoordinates = errors.New("outside sheet")
	ErrLog         = errors.New("unsafe log")
	ErrDestination = errors.New("invalid output")
	ErrFormat      = errors.New("lossy conversion")
)

func (r *Request) replay(path string) error {
	b, err := read(path, 4096)
	if err != nil || !utf8.Valid(b) {
		return ErrLog
	}
	r.Log = strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	col := 0
	sorted := false
	rows := r.Rows[1:]
	original := slices.Clone(rows)
	for _, cmd := range strings.Split(r.Log, "\n") {
		switch cmd {
		case "go-right":
			col++
		case "go-left":
			col--
		case "sort-asc", "sort-desc":
			sorted = true
			r.Ascending = cmd == "sort-asc"
			sort.SliceStable(rows, func(i, j int) bool {
				if r.Ascending {
					return rows[i][col] < rows[j][col]
				}
				return rows[i][col] > rows[j][col]
			})
		default:
			return ErrLog
		}
		if col < 0 || col >= len(rows[0]) {
			return ErrLog
		}
	}
	if !sorted {
		return ErrLog
	}
	r.First = slices.IndexFunc(original, func(row []string) bool { return slices.Equal(row, rows[0]) })
	return nil
}
