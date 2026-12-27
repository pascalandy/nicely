// Package client runs daff against private snapshots and checks its results.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"golang.org/x/sys/unix"
)

type Failure string

func (e Failure) Error() string { return string(e) }

const (
	invalid     Failure = "DAFF_INPUT_INVALID"
	limit       Failure = "DAFF_LIMIT"
	mismatch    Failure = "DAFF_PATCH_MISMATCH"
	lossy       Failure = "DAFF_LOSSY"
	destination Failure = "DAFF_OUTPUT_INVALID"
	conflict    Failure = "DAFF_OUTPUT_CONFLICT"
)

var errRuntime = errors.New("unexpected daff result")

type Result struct {
	InputFormat, OutputFormat, Comparison, Cause, Column string
	Line                                                 int
	Added, Removed, Changed, Conflicts, Rows             int
	Different, RoundTrip, Overwrite, OrderVerified       bool
	Bytes                                                int64
	Problem                                              *contract.Outcome
}
type work struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	dir      string
	*Result
}

func (w work) program(args ...string) wrap.Program {
	return wrap.Program{Name: "daff", Args: args, Manifest: w.manifest, Env: map[string]string{
		"PYTHONHOME": "", "PYTHONPATH": "", "PYTHONNOUSERSITE": "1", "PYTHONUTF8": "1", "PYTHONINSPECT": "", "PYTHONWARNINGS": "", "PYTHONOPTIMIZE": "", "PYTHONSAFEPATH": "1", "PYTHONDONTWRITEBYTECODE": "1", "LC_ALL": "C",
	}}
}

// sources/trials.txt records the conflict diagnostic on exit 1.
var conflicts = regexp.MustCompile("^([1-9][0-9]*) conflicts?$")

func (w work) run(op, out string, args ...string) error {
	argv := append([]string{op, "--output", out}, args...)
	ended, problem := wrap.Exec(w.ctx, w.call, w.program(argv...))
	if problem != nil {
		w.Problem = problem
		return errRuntime
	}
	log := strings.TrimSpace(string(ended.Stderr))
	if op == "diff" && ended.Exit == 1 && log == "" {
		return nil
	}
	if op == "merge" && ended.Exit == 1 {
		if m := conflicts.FindStringSubmatch(log); m != nil {
			n, e := strconv.Atoi(m[1])
			w.Conflicts = n
			return e
		}
	}
	if ended.Exit != 0 || log != "" {
		return errRuntime
	}
	return nil
}

func Execute(ctx context.Context, call provider.Call, manifest []byte, force bool) (Result, error) {
	var r Result
	if len(call.Args) < 2 {
		return r, invalid
	}
	out := call.Args[len(call.Args)-1]
	old, _ := os.Lstat(out)
	r.Overwrite = old != nil
	w := work{ctx, call, manifest, "", &r}
	if _, problem := wrap.Check(ctx, call, w.program()); problem != nil {
		r.Problem = problem
		return r, errRuntime
	}
	for _, path := range call.Args[:len(call.Args)-1] {
		if platform.CheckRegularInput(path) != nil {
			r.Cause = "file"
			r.Column = path
			return r, invalid
		}
		if platform.CheckDistinctPaths(path, out) != nil {
			return r, destination
		}
	}
	dry := call.Flags["dry-run"] == "true"
	pub := platform.FileOutput{Path: out, Replace: force || dry}
	dir, _ := filepath.Split(out)
	if dir == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm()&0o222 == 0 || unix.Access(dir, unix.W_OK|unix.X_OK) != nil {
		return r, destination
	}
	if err = pub.Check(); err != nil {
		if errors.Is(err, os.ErrExist) {
			return r, os.ErrExist
		}
		return r, destination
	}
	w.dir, err = os.MkdirTemp("", "daff-")
	if err != nil {
		return r, err
	}
	defer func() { _ = os.RemoveAll(w.dir) }()
	if dry {
		pub = platform.FileOutput{Path: w.path("preview")}
	}
	var data []byte
	produce := func(stage string) error {
		var e error
		data, e = w.process()
		if e != nil {
			return e
		}
		return os.WriteFile(stage, data, 0o600)
	}
	verify := func(f io.Reader) error {
		b, e := io.ReadAll(io.LimitReader(f, int64(len(data))+1))
		if e != nil || string(b) != string(data) {
			return errRuntime
		}
		now, e := os.Lstat(out)
		if old == nil && errors.Is(e, os.ErrNotExist) {
			return nil
		}
		if old == nil || e != nil || !os.SameFile(old, now) || old.Size() != now.Size() || old.Mode() != now.Mode() || !old.ModTime().Equal(now.ModTime()) {
			return conflict
		}
		return nil
	}
	r.Bytes, err = pub.Publish(produce, verify)
	if errors.Is(err, platform.ErrOutputChanged) || errors.Is(err, os.ErrExist) {
		err = conflict
	}
	return r, err
}
func (w work) path(name string) string { return filepath.Join(w.dir, name) }
