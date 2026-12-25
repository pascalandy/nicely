// Package client wraps qsv behind a fixed table of operations, private copies of the inputs, and safe publication.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// runLimit stops a query or a script that never ends.
const runLimit = 30 * time.Minute

// Client runs qsv through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// Request holds the checked words of one call. Args holds each named argument, and Inputs the repeated one.
type Request struct {
	Op     string
	Args   map[string]string
	Inputs []string
	Flags  map[string]string
	Force  bool
	DryRun bool
}

func (r Request) on(flag string) bool { return r.Flags[flag] == "true" }

// Result holds the answer of one call. Text is what a human reads, when the answer has no fixed sentence.
type Result struct {
	Data      map[string]any
	Text      string
	Notes     []string
	Overwrite bool
	Files     []string
	Bytes     int64
}

// job is one call in progress.
type job struct {
	Client
	ctx    context.Context
	call   provider.Call
	req    Request
	op     Op
	ws     *workspace
	notes  []string
	staged map[string]string
	inputs []string
}

// Run executes one operation. A dry run does all of the work in a private folder, and publishes nothing.
func (c Client) Run(ctx context.Context, call provider.Call, req Request) (res Result, err error) {
	op, ok := Ops[req.Op]
	if !ok {
		return Result{}, &RuntimeError{Detail: "no operation " + req.Op}
	}
	j := &job{Client: c, ctx: ctx, call: call, req: req, op: op, staged: map[string]string{}}
	if _, problem := wrap.Check(ctx, call, j.program(nil)); problem != nil {
		return Result{}, &WrapOutcomeError{Outcome: *problem}
	}
	if err := j.check(); err != nil {
		return Result{}, err
	}
	if j.ws, err = newWorkspace(); err != nil {
		return Result{}, &RuntimeError{Detail: err.Error()}
	}
	defer func() { err = errors.Join(err, j.ws.close()) }()
	if err := j.stage(); err != nil {
		return Result{}, err
	}
	switch {
	case op.Kind.cache():
		res, err = j.cache()
	case op.Kind.folder():
		res, err = j.writeFolder()
	case op.Kind.reads():
		res, err = j.read()
	default:
		res, err = j.writeFile()
	}
	res.Notes = j.notes
	return res, err
}

func (j *job) program(args []string) wrap.Program {
	p := wrap.Program{Name: "qsv", Args: args, Timeout: runLimit, Manifest: j.Manifest, OutputLimit: wrap.OutputLimit}
	if j.ws != nil {
		p.Env = j.ws.environment(j.keepsCache(), j.keepsCache() || j.op.NoTrial)
	}
	return p
}

// keepsCache reports a call that uses the cache of the caller. A dry run never adds a file to it.
func (j *job) keepsCache() bool {
	if j.req.DryRun && j.req.Flags["source"] != "" {
		return false
	}
	return j.op.Kind.cache() || strings.HasPrefix(j.op.Call, "get ")
}

// exec runs qsv, and maps each exit that accept does not name.
func (j *job) exec(p wrap.Program, accept ...int) (wrap.Ended, error) {
	end, problem := wrap.Exec(j.ctx, j.call, p)
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return j.judge(end, accept)
}

// judge maps the end of qsv to a typed error, and keeps its warnings.
func (j *job) judge(end wrap.Ended, accept []int) (wrap.Ended, error) {
	if end.Exit != 0 && !slices.Contains(accept, end.Exit) {
		return end, mapFailure(end.Exit, j.clean(string(end.Stderr)))
	}
	for line := range strings.Lines(j.clean(string(end.Stderr))) {
		if strings.Contains(line, "input passed through unchanged") {
			return end, &InvalidRequestError{Detail: strings.TrimSpace(line)}
		}
		low := strings.ToLower(line)
		if (strings.Contains(low, "warn") || strings.Contains(low, "skipp")) && len(j.notes) < 10 {
			j.notes = append(j.notes, strings.TrimSpace(line))
		}
	}
	return end, nil
}

// clean gives each private path back the name that the caller knows.
func (j *job) clean(text string) string {
	if j.ws == nil {
		return text
	}
	for private, name := range j.staged {
		text = strings.ReplaceAll(text, private, name)
	}
	return strings.ReplaceAll(text, j.ws.dir+string(filepath.Separator), "")
}

// check refuses a bad path before any work, so a run and its dry run agree.
func (j *job) check() error {
	if j.req.Flags["tolerance"] != "" && j.req.Flags["strategy"] != "nearest" {
		return &UsageError{Hint: "tolerance", Detail: j.req.Flags["tolerance"]}
	}
	files := j.files()
	for _, path := range files {
		if err := checkInput(path); err != nil {
			return err
		}
	}
	out, ok := j.req.Args["out"]
	if !ok {
		return nil
	}
	if strings.EqualFold(filepath.Ext(out), ".sz") && j.op.Kind != Snappy && j.op.Kind != Any {
		return &UsageError{Hint: "sz", Detail: out}
	}
	if want := extension[j.op.Kind]; want != "" && !strings.EqualFold(filepath.Ext(out), want) {
		return &UsageError{Hint: "extension", Detail: out}
	}
	for _, path := range files {
		if platform.CheckDistinctPaths(path, out) != nil {
			return &UsageError{Hint: "output", Detail: out}
		}
	}
	return outputError(out, platform.FileOutput{Path: out, Replace: j.req.Force}.Check())
}

// extension is the only one that qsv accepts for a kind, or that this provider can check. An image of a chart needs a web driver.
var extension = map[Kind]string{Chart: ".html", XLSX: ".xlsx", ODS: ".ods"}

// files lists each file that the call reads: its arguments, its repeated inputs, and the flags that name a file.
func (j *job) files() []string {
	files := slices.Clone(j.req.Inputs)
	for _, word := range strings.Fields(j.op.Call) {
		name, kind := argument(word)
		if kind != plain && j.req.Args[name] != "" {
			files = append(files, j.req.Args[name])
		}
	}
	for _, f := range j.op.flags() {
		if f.path && j.req.Flags[f.name] != "" {
			files = append(files, j.req.Flags[f.name])
		}
	}
	paths := []string{j.req.Flags["key-file"], j.req.Args["responses"]}
	if strings.HasPrefix(j.op.Call, "get ") {
		paths = append(paths, j.req.Flags["source"])
	}
	for _, path := range paths {
		if path != "" {
			files = append(files, path)
		}
	}
	return files
}

func decodeJSON(data []byte, into any) error {
	if err := json.Unmarshal(data, into); err != nil {
		return &RuntimeError{Detail: "qsv gave malformed JSON"}
	}
	return nil
}
