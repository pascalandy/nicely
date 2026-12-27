// Package client validates local operands and runs the csvkit programs.
package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const limit = 8 << 20

type Request struct {
	Diagnostics []Diagnostic
	Rows        int
	Op          Operation
	Values      map[string]string
	Program     wrap.Program
}

func invalid(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, "CSVKIT_INPUT", "csvkit.error", "csvkit.hint", nil)
	return &out
}

func Runtime(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "csvkit.runtime", "csvkit.retry", nil)
	return &out
}

func Prepare(ctx context.Context, call provider.Call, manifest []byte) (Request, *contract.Outcome) {
	op := Operations[call.Path]
	r := Request{[]Diagnostic{}, 0, op, map[string]string{}, wrap.Program{Name: op.Program, Manifest: manifest, Timeout: 45 * time.Second, OutputLimit: limit, Env: map[string]string{"LC_ALL": "C.UTF-8", "PYTHONUTF8": "1"}}}
	if _, problem := wrap.Check(ctx, call, r.Program); problem != nil {
		return r, problem
	}
	if len(call.Args) != len(op.Operands) {
		return r, invalid(call)
	}
	for i, key := range op.Operands {
		v := call.Args[i]
		if strings.TrimSpace(v) == "" {
			return r, invalid(call)
		}
		switch key {
		case "input", "other", "list", "schema":
			if platform.CheckRegularInput(v) != nil {
				return r, invalid(call)
			}
		case "query":
			// csvsql also interprets a query as a file name. Force literal SQL.
			if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(v)), "SELECT ") || strings.ContainsAny(v, ";\x00") {
				return r, invalid(call)
			}
			v = "SELECT * FROM (\n" + v + "\n)"
			if _, err := os.Stat(v); err == nil {
				return r, invalid(call)
			}
		}
		r.Values[key] = v
	}
	if call.Flags["output"] != "" {
		r.Values["output"] = call.Flags["output"]
	}
	if call.Flags["force"] == "true" && r.Values["output"] == "" {
		return r, invalid(call)
	}
	input := r.Values["input"]
	if other := r.Values["other"]; other != "" && separator(input) != separator(other) {
		return r, invalid(call)
	}
	if op.Program != "sql2csv" && (op.Program != "in2csv" || call.Path == "csvkit convert" && (strings.EqualFold(filepath.Ext(input), ".csv") || separator(input) == '\t')) {
		for _, key := range []string{"input", "other"} {
			if path := r.Values[key]; path != "" {
				if problem := r.validateCSV(call, path); problem != nil {
					return r, problem
				}
			}
		}
	}
	if call.Path == "csvkit insert" || call.Path == "csvkit create" {
		if _, problem := wrap.Check(ctx, call, wrap.Program{Name: "sql2csv", Manifest: manifest}); problem != nil {
			return r, problem
		}
	}
	return r, nil
}

func (r *Request) execute(ctx context.Context, call provider.Call) ([]byte, *contract.Outcome) {
	p := r.Program
	var capture bytes.Buffer
	p.Stdout = &capture
	// The remaining CSV readers default to commas and have no sniffer.
	switch p.Name {
	case "csvjoin", "csvjson", "csvlook", "csvsort", "csvsql", "csvstat", "in2csv":
		p.Args = append(p.Args, "--snifflimit", "0")
	}
	if separator(r.Values["input"]) == '\t' && p.Name != "sql2csv" && (p.Name != "in2csv" || call.Path == "csvkit convert") {
		p.Args = append(p.Args, "--tabs")
		if p.Name == "in2csv" {
			p.Args = append(p.Args, "--format", "csv")
		}
	}
	switch p.Name {
	case "csvjson", "csvjoin", "csvlook", "csvsql", "in2csv":
		if call.Flags["infer"] != "true" && call.Path != "csvkit schema" && call.Path != "csvkit dialect" {
			p.Args = append(p.Args, "--no-inference", "--blanks")
		}
	}
	if call.Path == "csvkit delimit" {
		if !single(r.Values["delimiter"]) {
			return nil, invalid(call)
		}
		for key, opt := range map[string]string{"quote": "--out-quotechar", "quoting": "--out-quoting", "escape": "--out-escapechar", "terminator": "--out-lineterminator"} {
			if v := call.Flags[key]; v != "" {
				if key == "quoting" && (!single(v) || !strings.Contains("012345", v)) || key != "terminator" && !single(v) {
					return nil, invalid(call)
				}
				p.Args = append(p.Args, opt+"="+v)
			}
		}
		if call.Flags["no-doublequote"] == "true" {
			p.Args = append(p.Args, "--out-no-doublequote")
		}
	}
	for _, option := range r.Op.Options {
		if key, ok := strings.CutPrefix(option, "@"); ok {
			last := len(p.Args) - 1
			p.Args[last] += "=" + r.Values[key]
		} else {
			p.Args = append(p.Args, option)
		}
	}
	if p.Name != "sql2csv" {
		p.Args = append(p.Args, "--", platform.FileArg(r.Values["input"]))
		if other := r.Values["other"]; other != "" {
			p.Args = append(p.Args, platform.FileArg(other))
		}
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, problem
	}
	if end.Exit != 0 {
		diagnostics, ok := parseDiagnostics(end.Stderr)
		if p.Name != "csvclean" || end.Exit != 1 || !ok {
			return nil, upstream(call, end.Stderr)
		}
		if checking(call.Path) {
			r.Diagnostics = diagnostics
		} else if call.Path != "csvkit omit" {
			return nil, failure(call, "ROWS")
		}
	}
	if call.Path == "csvkit drop" && len(bytes.TrimSpace(capture.Bytes())) == 0 {
		return nil, failure(call, "COLUMNS")
	}
	return capture.Bytes(), nil
}

func single(v string) bool {
	return utf8.RuneCountInString(v) == 1 && !strings.ContainsAny(v, "\x00\r\n")
}

func (r *Request) Read(ctx context.Context, call provider.Call) (string, *contract.Outcome) {
	if len(r.Diagnostics) > 0 {
		return "", nil
	}
	if call.Path == "csvkit workbook" {
		return r.workbook(ctx, call)
	}
	if call.Path == "csvkit export" {
		uri, err := readURI(r.Values["input"])
		if err != nil {
			return "", failure(call, "DATABASE")
		}
		r.Values["db"] = uri
	}
	var b []byte
	var problem *contract.Outcome
	if r.Op.Program == "csvsort" {
		b, problem = r.sort(ctx, call)
	} else {
		b, problem = r.execute(ctx, call)
	}
	if problem != nil {
		return "", problem
	}
	if checking(call.Path) && len(r.Diagnostics) > 0 {
		return "", nil
	}
	if call.Path == "csvkit delimit" {
		if len(b) == 0 || !utf8.Valid(b) || !bytes.HasSuffix(b, []byte(defaultTerm(call))) {
			return "", Runtime(call)
		}
	} else if !valid(call.Path, r.Op.Program, b) || !r.complete(call.Path, b) {
		return "", Runtime(call)
	}
	if len(b) > limit && r.Values["output"] == "" {
		return "", failure(call, "LIMIT")
	}
	return string(b), nil
}

func defaultTerm(call provider.Call) string {
	if v := call.Flags["terminator"]; v != "" {
		return v
	}
	return "\n"
}

func valid(path, program string, b []byte) bool {
	if !utf8.Valid(b) || len(b) == 0 {
		return false
	}
	switch path {
	case "csvkit json", "csvkit stats":
		return b[0] == '[' && json.Valid(b)
	case "csvkit geojson", "csvkit keyed":
		return b[0] == '{' && json.Valid(b)
	case "csvkit stream":
		for line := range bytes.Lines(b) {
			if line[0] != '{' || !json.Valid(line) {
				return false
			}
		}
		return true
	case "csvkit schema", "csvkit dialect":
		return bytes.Contains(b, []byte("CREATE TABLE "))
	case "csvkit count":
		_, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		return err == nil
	case "csvkit look":
		return b[0] == '|' && bytes.Contains(b, []byte("\n|"))
	case "csvkit columns":
		return strings.HasPrefix(strings.TrimSpace(string(b)), "1: ")
	case "csvkit sheets":
		return len(bytes.TrimSpace(b)) > 0
	case "csvkit asv":
		return bytes.HasSuffix(b, []byte{30})
	}
	if program == "csvstat" && path != "csvkit report" {
		return len(bytes.TrimSpace(b)) > 0
	}
	reader := csv.NewReader(bytes.NewReader(b))
	if path == "csvkit format" {
		reader.Comma = '\t'
	}
	if path == "csvkit cut" || path == "csvkit drop" {
		if b[len(b)-1] != '\n' {
			return false
		}
	}
	if program == "csvclean" {
		reader.FieldsPerRecord = -1
	}
	if _, err := reader.Read(); err != nil {
		return false
	}
	for {
		if _, err := reader.Read(); err != nil {
			return errors.Is(err, io.EOF)
		}
	}
}

func (r Request) workbook(ctx context.Context, call provider.Call) (string, *contract.Outcome) {
	dir, err := os.MkdirTemp("", "csvkit-")
	if err != nil {
		return "", Runtime(call)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	input := r.Values["input"]
	ext := strings.ToLower(filepath.Ext(input))
	if ext != ".xlsx" && ext != ".xls" {
		return "", invalid(call)
	}
	r.Values["input"] = filepath.Join(dir, "book"+ext)
	src, err := os.Open(input)
	if err != nil {
		return "", invalid(call)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.Create(r.Values["input"])
	if err != nil {
		return "", Runtime(call)
	}
	_, err = io.Copy(dst, src)
	if closeErr := dst.Close(); err != nil || closeErr != nil {
		return "", Runtime(call)
	}
	names := r
	names.Op.Options = []string{"--names"}
	raw, problem := names.execute(ctx, call)
	if problem != nil {
		return "", problem
	}
	labels := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if _, problem := r.execute(ctx, call); problem != nil {
		return "", problem
	}
	sheets := []Sheet{}
	for i, label := range labels {
		file := filepath.Join(dir, "book_"+strconv.Itoa(i)+".csv")
		b, err := os.ReadFile(file)
		if err != nil || !utf8.Valid(b) || label == "" {
			return "", Runtime(call)
		}
		sheets = append(sheets, Sheet{i, label, string(b)})
	}
	b, err := json.Marshal(sheets)
	if err != nil {
		return "", Runtime(call)
	}
	if len(b) > limit && r.Values["output"] == "" {
		return "", failure(call, "LIMIT")
	}
	return string(b), nil
}

type Sheet struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	CSV   string `json:"csv"`
}
