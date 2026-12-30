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

// Plan holds a validated local Unison invocation and its state folder.
type Plan struct {
	program wrap.Program
	state   string
}

func resolveRoot(s string) string {
	if s == "" || strings.Contains(s, "://") || strings.ContainsAny(s, "\x00\r\n") {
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

func validRelative(rel string) bool {
	if rel == "" || rel == "." || strings.Contains(rel, "://") || strings.ContainsAny(rel, "\x00\r\n") || strings.HasSuffix(rel, "/") {
		return false
	}
	return filepath.IsLocal(rel) && filepath.Clean(rel) == rel
}

func prepareBase(ctx context.Context, call provider.Call, manifest []byte, left, right string) (Plan, string, string, *contract.Outcome) {
	p := wrap.Program{
		Name:          "unison",
		Manifest:      manifest,
		DiscardStdout: true,
		Env: map[string]string{
			"UNISONLOCALHOSTNAME": "",
			"UNISONBACKUPDIR":     "",
			"LC_ALL":              "C",
			"NO_COLOR":            "1",
		},
	}
	if _, bad := wrap.Check(ctx, call, p); bad != nil {
		return Plan{}, "", "", bad
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return Plan{}, "", "", stateFailure(call)
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return Plan{}, "", "", stateFailure(call)
	}
	state := filepath.Join(home, ".ncly-unison")
	if info, err := os.Lstat(state); err == nil && !info.IsDir() || err != nil && !os.IsNotExist(err) {
		return Plan{}, "", "", stateFailure(call)
	}
	a, b := resolveRoot(left), resolveRoot(right)
	if a == "" || b == "" || overlaps(a, b) || overlaps(a, state) || overlaps(b, state) || platform.CheckDistinctPaths(a, b) != nil {
		return Plan{}, "", "", invalidInput(call)
	}
	p.Env["UNISON"] = state
	p.Args = []string{
		a, b, "-ui", "text", "-batch", "-terse", "-log=false", "-confirmbigdel=true",
		"-nodeletion", a, "-nodeletion", b, "-fastcheck", "false", "-perms", "0", "-dontchmod",
		"-color", "false",
	}
	return Plan{program: p, state: state}, a, b, nil
}

// PrepareSync validates two local roots and prepares a two-way synchronization plan.
func PrepareSync(ctx context.Context, call provider.Call, manifest []byte, left, right string) (Plan, *contract.Outcome) {
	plan, _, _, bad := prepareBase(ctx, call, manifest, left, right)
	if bad != nil {
		return Plan{}, bad
	}
	return plan, nil
}

// PreparePrefer validates two local roots and a conflict winner side.
func PreparePrefer(ctx context.Context, call provider.Call, manifest []byte, left, right, side string) (Plan, *contract.Outcome) {
	plan, a, b, bad := prepareBase(ctx, call, manifest, left, right)
	if bad != nil {
		return Plan{}, bad
	}
	var winner string
	switch side {
	case "left":
		winner = a
	case "right":
		winner = b
	default:
		return Plan{}, invalidInput(call)
	}
	plan.program.Args = append(plan.program.Args, "-prefer", winner)
	return plan, nil
}

// PreparePath validates two local roots and one relative path selector.
func PreparePath(ctx context.Context, call provider.Call, manifest []byte, left, right, relative string) (Plan, *contract.Outcome) {
	plan, _, _, bad := prepareBase(ctx, call, manifest, left, right)
	if bad != nil {
		return Plan{}, bad
	}
	if !validRelative(relative) {
		return Plan{}, invalidInput(call)
	}
	plan.program.Args = append(plan.program.Args, "-path", relative)
	return plan, nil
}

// Run executes the prepared local Unison plan and interprets its exit status and stderr.
func (p Plan) Run(ctx context.Context, call provider.Call) ([]string, *contract.Outcome) {
	if err := os.MkdirAll(p.state, 0o700); err != nil {
		return nil, stateFailure(call)
	}
	e, bad := wrap.Exec(ctx, call, p.program)
	if bad != nil {
		return nil, bad
	}
	return interpret(call, e)
}
