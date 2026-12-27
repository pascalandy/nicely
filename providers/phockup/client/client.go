// Package client verifies Phockup plans and publishes complete copy trees.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Copy identifies one source and its final destination.
type Copy struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// Occupied identifies a destination that would require replacement.
const Occupied contract.Code = "PHOCKUP_OCCUPIED"

// Collision identifies two inputs that would share a destination.
const Collision contract.Code = "PHOCKUP_COLLISION"

func failure(call provider.Call, code contract.Code) *contract.Outcome {
	message, hint := "runtime", "check"
	switch code {
	case contract.UsageInvalid:
		message, hint = "invalid", "fix"
	case Collision:
		message, hint = "collision", "split"
	case Occupied:
		message, hint = "occupied", "move"
	}
	o := provider.Fail(call, code, "phockup."+message, "phockup."+hint, nil)
	return &o
}

var layout = regexp.MustCompile(`^(YYYY|YY|MM|M|m|DDD|DD|U|W)([/-](YYYY|YY|MM|M|m|DDD|DD|U|W))*$`)

func options(flags map[string]string) ([]string, bool) {
	var args []string
	for _, k := range []string{"date", "from-date", "to-date"} {
		v, set := flags[k]
		if !set {
			continue
		}
		if k == "date" {
			if len(v) > 100 || !layout.MatchString(v) {
				return nil, false
			}
		} else if _, err := time.Parse(time.DateOnly, v); err != nil || strings.HasPrefix(v, "0000") {
			return nil, false
		}
		args = append(args, "--"+k, v)
	}
	return args, flags["to-date"] == "" || flags["from-date"] <= flags["to-date"]
}

func safe(path string) bool {
	return path != "" && utf8.ValidString(path) && !strings.ContainsAny(path, "\r\n\x00") && !strings.Contains(path, " => ")
}

func directory(path string) (string, bool) {
	if !safe(path) {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	abs, err := filepath.Abs(resolved)
	return abs, err == nil && safe(abs)
}

func paths(args []string) (string, string, contract.Code) {
	if len(args) != 2 || !safe(args[1]) {
		return "", "", contract.UsageInvalid
	}
	src, ok := directory(args[0])
	parent, name := filepath.Split(strings.TrimRight(args[1], "/"))
	if parent == "" {
		parent = "."
	}
	dir, valid := directory(parent)
	if !ok || !valid || name == "" || name == "." || name == ".." {
		return "", "", contract.UsageInvalid
	}
	dst := filepath.Join(dir, name)
	if _, err := os.Lstat(dst); err == nil {
		return "", "", Occupied
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", "", contract.UsageInvalid
	}
	rel, err := filepath.Rel(src, dst)
	if err != nil || filepath.IsLocal(rel) {
		return "", "", contract.UsageInvalid
	}
	return src, dst, ""
}

// Run previews every copy before letting Phockup write into a private sibling.
func Run(ctx context.Context, call provider.Call, manifest []byte) ([]Copy, *contract.Outcome) {
	p := wrap.Program{Manifest: manifest, Timeout: 90 * time.Second, Env: map[string]string{"LC_ALL": "C", "LOGLEVEL": "INFO"}}
	for _, name := range []string{"perl", "exiftool", "phockup"} {
		p.Name = name
		if _, problem := wrap.Check(ctx, call, p); problem != nil {
			return nil, problem
		}
	}
	flags, ok := options(call.Flags)
	if !ok {
		return nil, failure(call, contract.UsageInvalid)
	}
	src, dst, code := paths(call.Args)
	if code != "" {
		return nil, failure(call, code)
	}
	files, problem := inspect(ctx, call, p, src)
	if problem != nil {
		return nil, problem
	}
	p.Args = append([]string{src, dst, "--dry-run"}, flags...)
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, problem
	}
	copies, code := parse(string(e.Stderr), dst, files)
	if e.Exit != 0 || len(e.Stdout) != 0 {
		return nil, failure(call, contract.Runtime)
	}
	if code != "" {
		return nil, failure(call, code)
	}
	if len(copies) == 0 || call.Path == "phockup preview" || call.Flags["dry-run"] == "true" {
		return copies, nil
	}
	root, err := os.MkdirTemp(filepath.Dir(dst), ".phockup-")
	if err != nil {
		return nil, failure(call, contract.Runtime)
	}
	defer func() { _ = os.RemoveAll(root) }()
	stage := filepath.Join(root, "album")
	p.Args = append([]string{src, stage}, flags...)
	e, problem = wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, problem
	}
	if e.Exit != 0 || len(e.Stdout) != 0 || !strings.Contains(string(e.Stderr), " - [INFO] - Copied ") || !verify(stage, dst, copies, files) || ctx.Err() != nil {
		return nil, failure(call, contract.Runtime)
	}
	if err := move(stage, dst); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, failure(call, Occupied)
		}
		return nil, failure(call, contract.Runtime)
	}
	return copies, nil
}
