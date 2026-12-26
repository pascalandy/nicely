package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"io/fs"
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

// Failure identifies a refusal without exposing tool diagnostics.
type Failure struct {
	Code contract.Code
	Key  string
}

func (f *Failure) Error() string { return string(f.Code) }

var (
	invalid      = &Failure{"XLSX2CSV_INPUT_INVALID", "input"}
	missing      = &Failure{"XLSX2CSV_SHEET_MISSING", "sheet"}
	conflict     = &Failure{"XLSX2CSV_OUTPUT_CONFLICT", "conflict"}
	usage        = &Failure{contract.UsageInvalid, "usage"}
	runtimeError = &Failure{contract.Runtime, "runtime"}
	errRehearsal = errors.New("verified dry run")
)

// Result describes the checked bytes, including a dry run.
type Result struct {
	Bytes, Sheets, Review int
	Overwrite             bool
}

// Convert stages both modes beside the destination. Returning errRehearsal from
// verification prevents FileOutput from publishing the dry run.
func Convert(ctx context.Context, c provider.Call, manifest []byte, confirm func() *contract.Outcome) (Result, *contract.Outcome, *Failure) {
	var res Result
	if len(c.Args) != 2 {
		return res, nil, usage
	}
	in, out := c.Args[0], c.Args[1]
	old, statErr := os.Lstat(out)
	o := options(c.Flags)
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) || in == "-" || out == "-" || platform.CheckRegularInput(in) != nil || platform.CheckDistinctPaths(in, out) != nil {
		return res, nil, usage
	}
	res.Overwrite = old != nil
	dest := platform.FileOutput{Path: out, Replace: res.Overwrite}
	if dest.Check() != nil {
		return res, nil, usage
	}
	prog := wrap.Program{Name: "xlsx2csv", Manifest: manifest, OutputLimit: limit, Timeout: 60 * time.Second, Env: map[string]string{"PYTHONIOENCODING": "utf-8"}}
	if _, bad := wrap.Check(ctx, c, prog); bad != nil {
		return res, bad, nil
	}
	if old != nil && !o.on("force") {
		if o.on("dry-run") {
			return res, nil, &Failure{contract.ConfirmationRequired, "confirm"}
		}
		if denied := confirm(); denied != nil {
			return res, denied, nil
		}
	}
	var problem *contract.Outcome
	var data []byte
	produce := func(stage string) error {
		dir, _ := filepath.Split(stage)
		file := dir + "source.xlsx"
		sheets, err := snapshot(in, file)
		if err != nil {
			return err
		}
		selected, args, err := o.selectSheets(sheets)
		if err != nil {
			return err
		}
		res.Sheets = len(selected)
		for _, s := range selected {
			res.Review += s.review
		}
		prog.Args = append(args, "--", platform.FileArg(file))
		ended, bad := wrap.Exec(ctx, c, prog)
		if bad != nil {
			problem = bad
			return runtimeError
		}
		if ended.Exit != 0 {
			// sources/quoting.txt records the specific csv.writer refusal.
			if o["quoting"] == "none" && strings.HasSuffix(strings.TrimSpace(string(ended.Stderr)), "_csv.Error: need to escape, but no escapechar set") {
				return invalid
			}
			return runtimeError
		}
		data = ended.Stdout
		if len(data) == 0 {
			return invalid
		}
		if len(data) >= limit || len(ended.Stderr) > 0 || !o.validCSV(data, selected) {
			return runtimeError
		}
		res.Bytes = len(data)
		return os.WriteFile(stage, data, 0o600)
	}
	verify := func(r io.Reader) error {
		b, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(data, b) {
			return runtimeError
		}
		now, err := os.Lstat(out)
		if old == nil && !errors.Is(err, fs.ErrNotExist) || old != nil && (err != nil || !os.SameFile(old, now) || now.Mode() != old.Mode() || now.Size() != old.Size() || !now.ModTime().Equal(old.ModTime())) {
			return conflict
		}
		if o.on("dry-run") {
			return errRehearsal
		}
		return nil
	}
	_, err := dest.Publish(produce, verify)
	var fail *Failure
	switch {
	case err == nil || errors.Is(err, errRehearsal):
		return res, nil, nil
	case errors.As(err, &fail):
		return res, problem, fail
	case errors.Is(err, platform.ErrOutputChanged) || errors.Is(err, fs.ErrExist):
		return res, nil, conflict
	case errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist):
		return res, nil, usage
	default:
		return res, nil, runtimeError
	}
}

// Section lines are outside CSV quoting. Only recognize them at record boundaries.
func (o options) validCSV(data []byte, sheets []sheet) bool {
	if !utf8.Valid(data) || data[len(data)-1] != '\n' {
		return false
	}
	delimiter := ','
	if v := o["delimiter"]; v == "tab" {
		delimiter = '\t'
	} else if v != "" {
		delimiter, _ = utf8.DecodeRuneInString(v)
	}
	for i, s := range sheets {
		if o.on("all") {
			head := []byte("-------- " + strconv.Itoa(s.position) + " - " + s.Name + "\n")
			if !bytes.HasPrefix(data, head) {
				return false
			}
			data = data[len(head):]
		}
		r := csv.NewReader(bytes.NewReader(data))
		r.Comma = delimiter
		r.FieldsPerRecord = -1
		r.ReuseRecord = true
		rows := 0
		for len(data) > int(r.InputOffset()) {
			if rows == len(s.rows) && i+1 < len(sheets) && bytes.HasPrefix(data[r.InputOffset():], []byte("-------- ")) {
				break
			}
			record, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return false
			}
			if rows >= len(s.rows) || len(record) < s.rows[rows].width {
				return false
			}
			for col, value := range s.rows[rows].literals {
				if record[col] == value || o.on("hyperlinks") && strings.HasPrefix(record[col], "<a href=") && strings.HasSuffix(record[col], ">"+value+"</a>") {
					continue
				}
				if o.on("merge") && value == "" {
					continue
				}
				return false
			}
			rows++
		}
		if rows != len(s.rows) {
			return false
		}
		data = data[r.InputOffset():]
	}
	return len(data) == 0
}
