package client

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// GitMove operates on the caller's tracked file. A private staging link would
// leave the actual index unchanged. Only one move can be requested per call.
func (c Client) GitMove(ctx context.Context, call provider.Call, p Plan, dry bool) error {
	env := map[string]string{
		"GIT_CONFIG_COUNT": "2", "GIT_CONFIG_KEY_0": "core.hooksPath", "GIT_CONFIG_VALUE_0": "/dev/null",
		"GIT_CONFIG_KEY_1": "core.fsmonitor", "GIT_CONFIG_VALUE_1": "false",
	}
	git := wrap.Program{Name: "git", Manifest: c.Manifest, Env: env, Timeout: planTimeout}
	if _, problem := wrap.Check(ctx, call, git); problem != nil {
		return &WrapError{*problem}
	}
	change := Change{From: p.request.Files[0], To: p.request.Files[0]}
	if len(p.Changes) > 0 {
		change = p.Changes[0]
	}
	from, to := toolPath(change.From), toolPath(change.To)
	// The index can still hold a destination deleted from the working tree.
	entry := func(path string) (string, error) {
		git.Args = []string{"--literal-pathspecs", "ls-files", "--stage", "-z", "--", from, to}
		e, problem := wrap.Exec(ctx, call, git)
		if problem != nil {
			return "", &WrapError{*problem}
		}
		header, name, found := strings.Cut(string(e.Stdout), "\t")
		if e.Exit != 0 || !found || name != path+"\x00" || !strings.HasSuffix(header, " 0") || (!strings.HasPrefix(header, "100644 ") && !strings.HasPrefix(header, "100755 ")) {
			return "", usage("git", "expected one tracked file and an unused destination")
		}
		return header, nil
	}
	before, err := entry(change.From)
	if err != nil {
		return err
	}
	if len(p.Changes) == 0 {
		return nil
	}
	git.Args = []string{"mv", "--dry-run", "--", from, to}
	result, problem := wrap.Exec(ctx, call, git)
	if problem != nil {
		return &WrapError{*problem}
	}
	if result.Exit != 0 {
		return usage("git", "git refused the move")
	}
	if dry {
		return nil
	}
	info, err := os.Lstat(change.From)
	if err != nil || !os.SameFile(info, change.source) {
		return conflict(change.From)
	}
	if _, err := os.Lstat(change.To); !errors.Is(err, os.ErrNotExist) {
		return conflict(change.To)
	}
	// Pass the exact planned name to the fixed -g operation. No user command runs.
	prog := c.program([]string{"-g", "--", "$_=" + quote(to) + ";", from})
	for k, v := range env {
		prog.Env[k] = v
	}
	prog.Timeout = planTimeout
	if _, err := c.run(ctx, call, prog, p.request.Rule); err != nil {
		return err
	}
	after, err := entry(change.To)
	if err != nil || after != before {
		return conflict(change.To)
	}
	moved, err := os.Lstat(change.To)
	if err != nil || !os.SameFile(moved, change.source) {
		return conflict(change.To)
	}
	if _, err := os.Lstat(change.From); !errors.Is(err, os.ErrNotExist) {
		return conflict(change.From)
	}
	return nil
}
