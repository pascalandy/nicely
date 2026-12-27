package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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

// Transition reports the installed versions observed in a private project.
type (
	Transition struct{ Name, Before, After string }
	metadata   struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
)

var (
	packageName    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	packageVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$`)
)

func readMetadata(path string) (metadata, bool) {
	var m metadata
	if strings.Contains(path, ":") || strings.HasPrefix(path, "//") || platform.CheckRegularInput(path) != nil {
		return m, false
	}
	f, err := os.Open(path)
	if err != nil {
		return m, false
	}
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if closeErr := f.Close(); err != nil || closeErr != nil || len(b) > 4096 {
		return m, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	ok := dec.Decode(&m) == nil && dec.Decode(new(any)) == io.EOF && packageName.MatchString(m.Name) && packageVersion.MatchString(m.Version)
	return m, ok
}

// Rebuild each archive from validated values. No user tar entries, hooks or
// dependency specifiers reach the package manager.
func packageArchive(path string, m metadata) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err = tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o600, Size: int64(len(data))}); err != nil {
		return err
	}
	if _, err = tw.Write(data); err != nil {
		return err
	}
	if err = tw.Close(); err != nil {
		return err
	}
	if err = gz.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

func project(app, name, source string) error {
	deps := map[string]string{}
	if source != "" {
		deps[name] = "file:../" + source
	}
	b, err := json.Marshal(map[string]any{"name": "local-check", "dependencies": deps})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(app, "package.json"), b, 0o600)
}

func (c Client) runLocal(ctx context.Context, call provider.Call, root string, args ...string) *contract.Outcome {
	p := c.program(append(args, "--cwd", filepath.Join(root, "app"), "--ignore-scripts")...)
	p.Timeout = 8 * time.Second
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "BUN_") || strings.HasPrefix(strings.ToUpper(key), "NPM_") || key == "NODE_OPTIONS" {
			p.Env[key] = ""
		}
	}
	p.Env["HOME"] = filepath.Join(root, "home")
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
	out := provider.Fail(call, contract.Runtime, "bun.failed", "bun.retry", nil)
	return &out
}

// Local checks a single dependency without passing user paths to Bun.
func (c Client) Local(ctx context.Context, call provider.Call, op string) (Transition, *contract.Outcome) {
	var result Transition
	invalidInput := func() (Transition, *contract.Outcome) {
		out := provider.Fail(call, contract.UsageInvalid, "bun.localInvalid", "bun.localFix", nil)
		return result, &out
	}
	old, ok := readMetadata(call.Args[0])
	if !ok {
		return invalidInput()
	}
	target := old
	if op == "update" {
		target, ok = readMetadata(call.Args[1])
		if !ok || target.Name != old.Name || target.Version == old.Version {
			return invalidInput()
		}
	}
	base, err := filepath.Abs(os.TempDir())
	if err != nil {
		return result, localFailure(call)
	}
	root, err := os.MkdirTemp(base, "ncly-bun-")
	if err != nil {
		return result, localFailure(call)
	}
	defer func() { _ = os.RemoveAll(root) }()
	for _, dir := range []string{"home", "tmp", "cache"} {
		if os.Mkdir(filepath.Join(root, dir), 0o700) != nil {
			return result, localFailure(call)
		}
	}
	app := filepath.Join(root, "app")
	source := "old.tgz"
	if op == "add" {
		source = ""
	}
	if os.Mkdir(app, 0o700) != nil || packageArchive(filepath.Join(root, "old.tgz"), old) != nil || project(app, old.Name, source) != nil {
		return result, localFailure(call)
	}
	result.Name = old.Name
	module := filepath.Join(app, "node_modules", old.Name)
	installed := filepath.Join(module, "package.json")
	lock := filepath.Join(app, "bun.lock")
	args := []string{op}
	if op == "remove" || op == "update" {
		if problem := c.runLocal(ctx, call, root, "install"); problem != nil {
			return result, problem
		}
		current, valid := readMetadata(installed)
		if !valid || current != old {
			return result, localFailure(call)
		}
		result.Before = current.Version
		args = append(args, old.Name)
	}
	if op == "add" {
		args = append(args, "../old.tgz")
	}
	if op == "update" {
		source = "new.tgz"
		if packageArchive(filepath.Join(root, source), target) != nil || project(app, old.Name, source) != nil {
			return result, localFailure(call)
		}
	}
	before, err := os.ReadFile(lock)
	if (err != nil && !errors.Is(err, fs.ErrNotExist)) || (result.Before != "" && len(before) == 0) {
		return result, localFailure(call)
	}
	if problem := c.runLocal(ctx, call, root, args...); problem != nil {
		return result, problem
	}
	data, err := os.ReadFile(filepath.Join(app, "package.json"))
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err != nil || json.Unmarshal(data, &pkg) != nil {
		return result, localFailure(call)
	}
	ref, declared := pkg.Dependencies[old.Name]
	if op == "remove" {
		if _, err = os.Lstat(module); declared || !errors.Is(err, fs.ErrNotExist) {
			return result, localFailure(call)
		}
		return result, nil
	}
	current, valid := readMetadata(installed)
	after, err := os.ReadFile(lock)
	if op == "add" {
		source = "old.tgz"
	}
	if !valid || current != target || err != nil || len(after) == 0 || bytes.Equal(before, after) || strings.TrimPrefix(ref, "file:") != "../"+source {
		return result, localFailure(call)
	}
	result.After = current.Version
	return result, nil
}
