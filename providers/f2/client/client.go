// Package client validates read-only f2 plans before applying exclusive renames.
package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const Occupied contract.Code = "F2_OCCUPIED"

func failure(call provider.Call, err error) *contract.Outcome {
	code, msg, hint := contract.Runtime, "failed", "inspect"
	switch {
	case errors.Is(err, errInvalid):
		code, msg, hint = contract.UsageInvalid, "invalid", "fix"
	case errors.Is(err, errOccupied):
		code, msg, hint = Occupied, "occupied", "free"
	}
	out := provider.Fail(call, code, "f2."+msg, "f2."+hint, nil)
	return &out
}

type row struct {
	Status, Source, Target string
	Base                   string `json:"base_dir"`
	Destination            string `json:"target_dir"`
	Dir                    *bool  `json:"is_dir"`
}

type request struct {
	source, target, cwd string
	mapping             map[string]Change
	pattern             *regexp.Regexp
	replacement         string
	empty               map[string]os.FileInfo
}

func readMap(ctx context.Context, path string, undo bool) (map[string]Change, error) {
	info, err := os.Lstat(path)
	_, parentErr := folder(filepath.Dir(path))
	if err != nil || parentErr != nil || !info.Mode().IsRegular() || !safe(path) || platform.CheckRegularInput(path) != nil {
		return nil, errInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errInvalid
	}
	var changes []Change
	if undo {
		if json.Unmarshal(data, &changes) != nil {
			return nil, errInvalid
		}
		for n, c := range changes {
			if len(c.Digest) != 64 {
				return nil, errInvalid
			}
			changes[n].From, changes[n].To = c.To, c.From
		}
	} else {
		records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
		if err != nil {
			return nil, errInvalid
		}
		for _, pair := range records {
			if len(pair) != 2 {
				return nil, errInvalid
			}
			changes = append(changes, Change{From: pair[0], To: pair[1]})
		}
	}
	if len(changes) == 0 {
		return nil, errInvalid
	}
	m := map[string]Change{}
	for _, c := range changes {
		if _, ok := m[c.From]; ok || protectsInput(c.From, path) {
			return nil, errInvalid
		}
		if err := c.prepare(ctx); err != nil {
			return nil, err
		}
		m[c.From] = c
	}
	return m, nil
}

func (r *request) args(ctx context.Context, call provider.Call) ([]string, func(), error) {
	a := call.Args
	if call.Path == "f2 csv" || call.Path == "f2 undo" {
		m, err := readMap(ctx, a[0], call.Path == "f2 undo")
		if err != nil {
			return nil, nil, err
		}
		r.mapping = m
		r.cwd, err = os.Getwd()
		if err != nil {
			return nil, nil, err
		}
		f, err := os.CreateTemp("", "f2-*.csv")
		if err != nil {
			return nil, nil, err
		}
		cleanup := func() { _ = os.Remove(f.Name()) }
		w := csv.NewWriter(f)
		for _, c := range m {
			_ = w.Write([]string{filepath.Join(r.cwd, c.From), filepath.Join(r.cwd, c.To)})
		}
		w.Flush()
		if err = f.Close(); err != nil || w.Error() != nil {
			cleanup()
			return nil, nil, errDrift
		}
		return []string{"--csv", f.Name()}, cleanup, nil
	}
	r.source, r.target = a[0], a[0]
	if _, err := folder(r.source); err != nil {
		return nil, nil, errInvalid
	}
	var opts []string
	var find, repl string
	if call.Path == "f2 clean" {
		var err error
		find, err = r.emptyPattern()
		if err != nil {
			return nil, nil, err
		}
		repl = "$1"
	} else {
		find, repl = a[1], a[2]
	}
	pattern, err := regexp.Compile(find)
	if err != nil || find == "" || strings.ContainsAny(repl, "/{}\\\r\n") {
		return nil, nil, errInvalid
	}
	r.pattern, r.replacement = pattern, repl
	switch call.Path {
	case "f2 directories", "f2 clean":
		opts = append(opts, "-D")
	case "f2 pair":
		opts = append(opts, "-p")
	case "f2 resolve":
		opts = append(opts, "-F")
	}
	if call.Path == "f2 move" || call.Path == "f2 clean" {
		r.target = a[len(a)-1]
		if _, err := folder(r.target); err != nil || r.target == r.source {
			return nil, nil, errInvalid
		}
		opts = append(opts, "-t", platform.FileArg(r.target))
	}
	if call.Path != "f2 clean" {
		if err := r.validateNames(call.Path); err != nil {
			return nil, nil, err
		}
	}
	return append(opts, "-f", find, "-r", repl, "--", platform.FileArg(r.source)), func() {}, nil
}

func Run(ctx context.Context, call provider.Call, manifest []byte) ([]Change, *contract.Outcome) {
	p := wrap.Program{Name: "f2", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"F2_DEFAULT_OPTS": "", "NO_COLOR": "1", "LC_ALL": "C"}}
	if _, bad := wrap.Check(ctx, call, p); bad != nil {
		return nil, bad
	}
	var r request
	args, cleanup, err := r.args(ctx, call)
	if err != nil {
		return nil, failure(call, err)
	}
	defer cleanup()
	p.Args = append([]string{"--json"}, args...)
	end, bad := wrap.Exec(ctx, call, p)
	if bad != nil {
		return nil, bad
	}
	// intake.toml experiments with a collision and an empty search.
	diagnostic := strings.TrimSpace(string(end.Stderr))
	if end.Exit == 1 && diagnostic == "conflict: resolve manually or use -F/--fix-conflicts" {
		return nil, failure(call, errOccupied)
	}
	if end.Exit == 0 && diagnostic == "the search criteria didn't match any files" && len(end.Stdout) == 0 && r.mapping == nil {
		return []Change{}, nil
	}
	if end.Exit != 0 || diagnostic != "" {
		out := end.Failed()
		return nil, &out
	}
	changes, err := r.decode(ctx, call.Path, end.Stdout)
	if err == nil && call.Path != "f2 preview" && call.Flags["dry-run"] != "true" {
		err = apply(ctx, changes)
	}
	if err != nil {
		return nil, failure(call, err)
	}
	return changes, nil
}
