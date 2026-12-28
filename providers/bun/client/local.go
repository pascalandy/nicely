package client

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Transition struct{ Name, Before, After string }

func (c Client) runLocal(ctx context.Context, call provider.Call, root string, args ...string) *contract.Outcome {
	p := c.program(append(args, "--cwd", filepath.Join(root, "app"), "--ignore-scripts")...)
	p.Timeout = 8 * time.Second
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key != "PATH" {
			p.Env[key] = ""
		}
	}
	p.Env["NO_COLOR"] = "1"
	p.Env["HOME"] = filepath.Join(root, "home")
	p.Env["XDG_DATA_HOME"] = p.Env["HOME"]
	p.Env["XDG_STATE_HOME"] = p.Env["HOME"]
	p.Env["XDG_CONFIG_HOME"] = p.Env["HOME"]
	p.Env["XDG_CACHE_HOME"] = filepath.Join(root, "cache")
	p.Env["BUN_INSTALL_CACHE_DIR"] = filepath.Join(root, "cache")
	p.Env["BUN_INSTALL_AUTO"] = "disable"
	p.Env["TMPDIR"] = filepath.Join(root, "tmp")
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return problem
	}
	if end.Exit != 0 {
		out := end.Failed()
		return &out
	}
	return nil
}

func localFailure(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "bun.projectFailed", "bun.retry", nil)
	return &out
}

func safeTree(dir string, input bool) bool {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() && !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		if input {
			switch strings.ToLower(d.Name()) {
			case "node_modules", ".npmrc", "bunfig.toml", "bun.lockb", "package-lock.json", "yarn.lock", "pnpm-lock.yaml":
				return fs.ErrInvalid
			}
		}
		return nil
	}) == nil
}

func cleanPath(path string) string {
	if path == "" || path == "-" || strings.Contains(path, ":") || strings.HasPrefix(path, "//") {
		return ""
	}
	for _, part := range strings.Split(path, "/") {
		if part == ".." {
			return ""
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return platform.SystemPath(abs)
}

func plainDir(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	st, e := os.Stat(path)
	return err == nil && e == nil && st.IsDir() && real == path
}

func (p project) change(dir, op string, args []string) (Transition, bool) {
	var r Transition
	deps, _ := p.manifest["dependencies"].(object)
	if op == "install" {
		return r, true
	}
	if op != "add" {
		r.Name = args[1]
		old, ok := p.packages[r.Name]
		if !ok {
			return r, false
		}
		r.Before = old.version
		if op == "remove" {
			delete(deps, r.Name)
			delete(p.packages, r.Name)
			if len(deps) == 0 {
				delete(p.manifest, "dependencies")
			}
			return r, true
		}
	}
	ref := "./" + strings.TrimPrefix(args[len(args)-2], "./")
	if op == "update" {
		ref = "file:" + ref
	}
	name, d := readArchive(dir, ref)
	_, exists := p.packages[name]
	if name == "" || op == "add" && exists || op == "update" && (name != r.Name || d.version == r.Before) {
		return r, false
	}
	r.Name = name
	r.After = d.version
	if deps == nil {
		deps = object{}
		p.manifest["dependencies"] = deps
	}
	deps[name] = ref
	p.packages[name] = d
	return r, true
}

func (p project) verified(dir string) bool {
	if !safeTree(dir, false) {
		return false
	}
	actual, ok := readProject(dir)
	if !ok || !maps.Equal(actual.packages, p.packages) || !reflect.DeepEqual(actual.manifest, p.manifest) || !p.lock(dir, true) {
		return false
	}
	for name, d := range p.packages {
		b, err := os.ReadFile(filepath.Join(dir, "node_modules", name, "package.json"))
		m := document(b)
		if err != nil || m["name"] != name || m["version"] != d.version {
			return false
		}
	}
	return true
}

func (c Client) execute(ctx context.Context, call provider.Call, root, op string, p project, r Transition) *contract.Outcome {
	dir := filepath.Join(root, "app")
	args := []string{op}
	switch op {
	case "add":
		args = append(args, p.packages[r.Name].ref)
	case "remove":
		args = append(args, r.Name)
	case "update":
		b, err := json.MarshalIndent(p.manifest, "", "  ")
		if err != nil || os.WriteFile(filepath.Join(dir, "package.json"), b, 0o600) != nil {
			return localFailure(call)
		}
		args = append(args, r.Name)
	case "install":
		if _, err := os.Stat(filepath.Join(dir, "bun.lock")); err == nil {
			args = append(args, "--frozen-lockfile")
		}
	}
	if problem := c.runLocal(ctx, call, root, args...); problem != nil {
		return problem
	}
	if !p.verified(dir) {
		return localFailure(call)
	}
	if op == "remove" {
		if _, err := os.Lstat(filepath.Join(dir, "node_modules", r.Name)); !errors.Is(err, fs.ErrNotExist) {
			return localFailure(call)
		}
	}
	return nil
}

func (c Client) Local(ctx context.Context, call provider.Call, op string) (Transition, *contract.Outcome) {
	bad := func() (Transition, *contract.Outcome) {
		out := provider.Fail(call, contract.UsageInvalid, "bun.localInvalid", "bun.localFix", nil)
		return Transition{}, &out
	}
	src := cleanPath(call.Args[0])
	dst := cleanPath(call.Args[len(call.Args)-1])
	parent := filepath.Dir(dst)
	rel, err := filepath.Rel(src, dst)
	if err != nil || dst == "" || !plainDir(src) || !plainDir(parent) || rel == "." || filepath.IsLocal(rel) || !safeTree(src, true) {
		return bad()
	}
	if _, err := os.Lstat(dst); err == nil {
		return Transition{}, destination(call, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return bad()
	}
	p, ok := readProject(src)
	if !ok || !p.lock(src, false) {
		return bad()
	}
	result, ok := p.change(src, op, call.Args)
	if !ok {
		return bad()
	}
	if call.Flags["dry-run"] == "true" {
		_, problem := wrap.Check(ctx, call, c.program())
		return result, problem
	}
	root, err := os.MkdirTemp(parent, ".ncly-bun-")
	if err != nil {
		return result, localFailure(call)
	}
	defer func() { _ = os.RemoveAll(root) }()
	for _, d := range []string{"home", "cache", "tmp", "app"} {
		if os.Mkdir(filepath.Join(root, d), 0o700) != nil {
			return result, localFailure(call)
		}
	}
	dir := filepath.Join(root, "app")
	if os.CopyFS(dir, os.DirFS(src)) != nil || !safeTree(dir, true) {
		return bad()
	}
	staged, ok := readProject(dir)
	if !ok || !staged.lock(dir, false) {
		return bad()
	}
	again, ok := staged.change(dir, op, call.Args)
	if !ok || again != result || !reflect.DeepEqual(staged, p) {
		return bad()
	}
	if problem := c.execute(ctx, call, root, op, p, result); problem != nil {
		return result, problem
	}
	if err := publishDirectory(dir, dst); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return result, destination(call, err)
		}
		return result, localFailure(call)
	}
	return result, nil
}
