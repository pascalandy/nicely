// Package client runs local text-mode Unison without loading user profiles.
package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Plan struct {
	program wrap.Program
	state   string
}

func root(s string) string {
	if strings.Contains(s, "://") || strings.ContainsAny(s, "\r\n") || s == "" {
		return ""
	}
	path, err := filepath.EvalSymlinks(s)
	if err != nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return abs
}

func overlaps(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") || a == "/" || b == "/"
}

func invalid(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, "UNISON_INVALID_INPUT", "unison.invalid", "unison.hint", nil)
	return &out
}

func stateFailure(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "unison.state", "unison.state-hint", nil)
	return &out
}

func Prepare(ctx context.Context, call provider.Call, manifest []byte) (Plan, *contract.Outcome) {
	p := wrap.Program{Name: "unison", Manifest: manifest, DiscardStdout: true}
	if _, bad := wrap.Check(ctx, call, p); bad != nil {
		return Plan{}, bad
	}
	a, b := root(call.Args[0]), root(call.Args[1])
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return Plan{}, stateFailure(call)
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return Plan{}, stateFailure(call)
	}
	state := filepath.Join(home, ".ncly-unison")
	if info, err := os.Lstat(state); err == nil && !info.IsDir() || err != nil && !os.IsNotExist(err) {
		return Plan{}, stateFailure(call)
	}
	if a == "" || b == "" || overlaps(a, b) || overlaps(a, state) || overlaps(b, state) || platform.CheckDistinctPaths(a, b) != nil {
		return Plan{}, invalid(call)
	}
	p.Env = map[string]string{"UNISON": state, "LC_ALL": "C"}
	p.Args = []string{
		a, b, "-ui", "text", "-batch", "-terse", "-log=false", "-confirmbigdel=true", "-nodeletion", a, "-nodeletion", b,
		"-fastcheck", "false", "-perms", "0", "-dontchmod",
	}
	switch call.Path {
	case "unison prefer":
		side := map[string]string{"left": a, "right": b}[call.Args[2]]
		if side == "" {
			return Plan{}, invalid(call)
		}
		p.Args = append(p.Args, "-prefer", side)
	case "unison path":
		rel := call.Args[2]
		if !filepath.IsLocal(rel) || rel == "." || filepath.Clean(rel) != rel || strings.Contains(rel, "://") || strings.ContainsAny(rel, "\r\n") {
			return Plan{}, invalid(call)
		}
		p.Args = append(p.Args, "-path", rel)
	}
	return Plan{p, state}, nil
}

// Run interprets text-mode exits from sources/help.txt and the skipped lines
// observed in intake.toml. A skipped conflict is not a failed transfer.
func (p Plan) Run(ctx context.Context, call provider.Call) ([]string, *contract.Outcome) {
	if err := os.MkdirAll(p.state, 0o700); err != nil {
		return nil, stateFailure(call)
	}
	e, bad := wrap.Exec(ctx, call, p.program)
	if bad != nil {
		return nil, bad
	}
	var out contract.Outcome
	switch e.Exit {
	case 0:
		return []string{}, nil
	case 1:
		items := []string{}
		for line := range strings.SplitSeq(string(e.Stderr), "\n") {
			if item, ok := strings.CutPrefix(line, "  skipped: "); ok && item != "" {
				items = append(items, item)
			}
		}
		if len(items) > 0 {
			return items, nil
		}
		out = e.Malformed()
	case 2:
		out = provider.Fail(call, "UNISON_INCOMPLETE", "unison.partial", "unison.inspect", nil)
	default:
		out = e.Failed()
	}
	return nil, &out
}
