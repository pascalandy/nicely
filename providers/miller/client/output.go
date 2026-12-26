package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Result reports an answer, a written file, or the plan of a dry run.
type Result struct {
	Records   []json.RawMessage
	Lines     []string
	Bytes     int64
	Overwrite bool
}

// Run answers with the result, or writes it to the output file.
// A dry run does the same work on a private file, so it refuses what the run refuses.
func (c Client) Run(ctx context.Context, call provider.Call, r Request) (Result, error) {
	p, err := c.prepare(ctx, call, r)
	if err != nil {
		return Result{}, err
	}
	var res Result
	if r.Output == "" {
		return res, c.read(ctx, call, p, nil, &res)
	}
	for _, path := range r.files() {
		if platform.CheckDistinctPaths(path, r.Output) != nil {
			return res, c.refuse(ctx, call, usage("output", r.Output))
		}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		return res, c.refuse(ctx, call, outputError(r.Output, err, usage("output", r.Output)))
	}
	_, statErr := os.Lstat(r.Output)
	res.Overwrite = statErr == nil
	produce := func(stage string) error { return c.produce(ctx, call, p, stage, &res) }
	verify := func(f io.Reader) error { return p.verify(f) }
	if r.DryRun {
		return res, rehearse(produce, verify)
	}
	res.Bytes, err = out.Publish(produce, verify)
	if err != nil && !typed(err) {
		err = outputError(r.Output, err, drift(err.Error()))
	}
	return res, err
}

func (c Client) read(ctx context.Context, call provider.Call, p plan, own []string, res *Result) error {
	text, err := c.answer(ctx, call, p, own)
	if err != nil {
		return err
	}
	if p.Verb.Aux {
		res.Lines = strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
		if len(text) == 0 {
			res.Lines = []string{}
		}
		return nil
	}
	res.Records, err = records(text)
	return err
}

// produce makes the whole file at stage, which nobody else can read.
func (c Client) produce(ctx context.Context, call provider.Call, p plan, stage string, res *Result) error {
	switch {
	case p.Verb.Name == "tee":
		return private(func(dir string) error { return c.tee(ctx, call, p, stage, filepath.Join(dir, "first"), res) })
	case p.Verb.Aux || nested(p.to):
		return c.write(ctx, call, p, p.args(p.to, nil), stage)
	}
	return c.guarded(ctx, call, p, stage)
}

// tee answers with the records, while mlr writes the file itself. So the file must exist with private permissions first.
// When its writer fails, mlr exits 0, exits 1, or never ends. So the same records go through cat first, and both files must be equal.
func (c Client) tee(ctx context.Context, call provider.Call, p plan, stage, first string, res *Result) error {
	if !nested(p.to) {
		same := p
		same.Verb, same.words = Verb{Name: "cat"}, words{main: p.words.main}
		if err := c.guarded(ctx, call, same, first); err != nil {
			return err
		}
	}
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return err
	}
	if err := c.read(ctx, call, p, append(formatOption("o", p.to), stage), res); err != nil {
		return err
	}
	if err := notEmpty(stage); err != nil || nested(p.to) {
		return err
	}
	want, err := os.ReadFile(first)
	if err != nil {
		return drift(err.Error())
	}
	got, err := os.ReadFile(stage)
	if err != nil {
		return drift(err.Error())
	}
	if !bytes.Equal(got, want) {
		return drift("mlr tee wrote another file than mlr cat")
	}
	return nil
}

func notEmpty(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return drift(err.Error())
	}
	if info.Size() == 0 {
		return &Error{Code: CodeEmptyOutput}
	}
	return nil
}

func rehearse(produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-miller-")
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "out")
	if err := produce(stage); err != nil {
		if typed(err) {
			return err
		}
		return drift(err.Error())
	}
	f, err := os.Open(stage)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	return verify(f)
}

// ends holds the last byte of a whole file, when it is no line feed.
var ends = map[string]byte{"asv": 0x1e, "usv": 0x9e}

// verify reads the whole file. Each JSON record must decode, and the last record must have its end.
func (p plan) verify(r io.Reader) error {
	tail := &tailReader{r: r}
	var err error
	switch p.to {
	case "json":
		err = readList(tail)
	case "jsonl":
		_, err = readRecords(tail, func(json.RawMessage) {})
	default:
		_, err = io.Copy(io.Discard, tail)
	}
	if err != nil {
		return err
	}
	want, ok := ends[p.to]
	switch {
	case p.Verb.Name == "unhex", p.Verb.Name == "termcvt" && tail.last == '\r':
		return nil
	case !ok:
		want = '\n'
	}
	if tail.last != want {
		return drift("mlr cut its output short")
	}
	return nil
}

// readList decodes the one list that Miller writes as JSON.
func readList(r io.Reader) error {
	dec := json.NewDecoder(r)
	if start, err := dec.Token(); err != nil || start != json.Delim('[') {
		return drift("mlr wrote no JSON list")
	}
	for dec.More() {
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return drift("mlr wrote malformed JSON")
		}
		if err := validText(v); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return drift("mlr cut its JSON short")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return drift("mlr wrote more than one JSON list")
	}
	return nil
}

func outputError(path string, err, fallback error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{Code: CodeOutputConflict, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Path: path}
	}
	return fallback
}

// OverwriteError reports an occupied output path that nobody allowed to replace.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "the output exists: " + e.Path }

// tailReader keeps the last byte that it read.
type tailReader struct {
	r    io.Reader
	last byte
}

func (t *tailReader) Read(b []byte) (int, error) {
	n, err := t.r.Read(b)
	if n > 0 {
		t.last = b[n-1]
	}
	return n, err
}
