package client

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func runtimeSafe(dir string) bool {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type().IsRegular() {
			return nil
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return fs.ErrInvalid
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil || !strings.HasPrefix(real, dir+"/python/") {
			return fs.ErrInvalid
		}
		return nil
	}) == nil
}

func pythonUninstall(ctx context.Context, c provider.Call, p wrap.Program) (Action, *contract.Outcome) {
	target, out := c.Args[0], c.Args[1]
	state, ok := localDirectory(out)
	if !ok || !pin.MatchString(target) || !runtimeSafe(state) {
		return Action{}, badPath(c)
	}
	marker := state + "/.ncly-runtime"
	matches := func() bool {
		st, err := os.Lstat(marker)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(target)) {
			return false
		}
		id, err := os.ReadFile(marker)
		return err == nil && string(id) == target
	}
	if !matches() {
		return Action{}, badPath(c)
	}
	p.Env["UV_PYTHON_INSTALL_DIR"] = state + "/python"
	p.Env["UV_PYTHON_BIN_DIR"] = state + "/bin"
	p.Args = []string{"--offline", "--no-config", "python", "uninstall", target}
	return Action{Words: []string{"uv", "python", "uninstall", target, out}, Output: out, Apply: func() *contract.Outcome {
		if !runtimeSafe(state) || !matches() {
			return badPath(c)
		}
		e, issue := execute(ctx, c, p)
		if issue != nil {
			return issue
		}
		entries, err := os.ReadDir(state + "/python")
		if err != nil {
			return failed(c)
		}
		for _, d := range entries {
			if strings.HasPrefix(d.Name(), "cpython-"+target+".") {
				return failed(c)
			}
		}
		if !strings.Contains(string(e.Stderr), "Uninstalled ") || restrictTree(state) != nil || os.Remove(marker) != nil {
			return failed(c)
		}
		return nil
	}}, nil
}
