package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "oxipng"

// Client holds the manifest that declares oxipng.
type Client struct{ Manifest []byte }

// session is one private folder with a copy of each input. oxipng never sees a path of the caller.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
}

// open checks oxipng, then makes the private folders. The caller runs the returned function at the end.
func (c Client) open(ctx context.Context, call provider.Call) (*session, func(), error) {
	s := &session{ctx: ctx, call: call, manifest: c.Manifest}
	if err := s.check(); err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "ncly-oxipng-")
	if err != nil {
		return nil, nil, err
	}
	s.dir = dir
	done := func() { _ = os.RemoveAll(dir) }
	for _, name := range []string{"in", "out"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			done()
			return nil, nil, err
		}
	}
	return s, done, nil
}

// program clears the variables that change the log and the threads of oxipng.
func (s *session) program(args []string) wrap.Program {
	env := map[string]string{"LC_ALL": "C", "RUST_LOG": "", "RUST_LOG_STYLE": "", "RAYON_NUM_THREADS": "", "RAYON_RS_NUM_CPUS": ""}
	return wrap.Program{Name: program, Args: args, Manifest: s.manifest, Env: env}
}

// check also gives the outcome of a signal that came between two runs.
func (s *session) check() error {
	if _, problem := wrap.Check(s.ctx, s.call, s.program(nil)); problem != nil {
		return &WrapError{*problem}
	}
	return s.ctx.Err()
}

func (s *session) path(folder string, i int) string {
	return filepath.Join(s.dir, folder, strconv.Itoa(i)+".png")
}

// report is one entry of the JSON answer of oxipng.
type report struct {
	Input   string `json:"input"`
	Status  string `json:"status"`
	Error   string `json:"error"`
	InSize  *int64 `json:"insize"`
	OutSize *int64 `json:"outsize"`
}

// run starts oxipng once for all the private copies, and gives the size of each result.
// oxipng can exit 0 while a file failed, so only the entry of each file says how it ended.
func (s *session) run(inputs []source, folder string, args []string) ([]int64, error) {
	index := map[string]int{}
	for i := range inputs {
		index[s.path(folder, i)] = i
		args = append(args, s.path(folder, i))
	}
	ended, problem := wrap.Exec(s.ctx, s.call, s.program(args))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	var answer struct {
		Results []report `json:"results"`
	}
	if err := json.Unmarshal(ended.Stdout, &answer); err != nil {
		return nil, drift("no JSON answer")
	}
	sizes, found := make([]int64, len(inputs)), 0
	for _, r := range answer.Results {
		i, ok := index[r.Input]
		if !ok {
			return nil, drift("an unknown or repeated input")
		}
		delete(index, r.Input)
		if r.Status == "error" {
			return nil, mapTool(inputs[i].path, r.Error)
		}
		if r.Status != "success" || r.InSize == nil || r.OutSize == nil || *r.InSize != inputs[i].size || *r.OutSize < 1 {
			return nil, drift("a malformed entry")
		}
		sizes[i], found = *r.OutSize, found+1
	}
	if ended.Exit != 0 || found != len(inputs) {
		return nil, drift("a missing entry or an exit other than 0")
	}
	return sizes, nil
}

// Estimate is the size that a file would have.
type Estimate struct {
	Input         string
	Before, After int64
}

// Estimate asks oxipng for the size of each result, and writes no file of the caller.
func (c Client) Estimate(ctx context.Context, call provider.Call, r Request) ([]Estimate, error) {
	inputs, err := r.sources()
	if err != nil {
		return nil, err
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, err
	}
	defer done()
	for i := range inputs {
		if err := s.load(&inputs[i], s.path("in", i), r.Options); err != nil {
			return nil, err
		}
	}
	sizes, err := s.run(inputs, "in", append(r.args(), "--dry-run"))
	if err != nil {
		return nil, err
	}
	list := make([]Estimate, len(inputs))
	for i, in := range inputs {
		list[i] = Estimate{Input: in.path, Before: in.size, After: sizes[i]}
	}
	return list, nil
}
