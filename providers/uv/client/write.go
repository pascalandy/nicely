package client

import (
	"bytes"
	"context"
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
	"github.com/pelletier/go-toml/v2"
)

type project struct {
	Project struct {
		Name         string
		Version      string
		Dependencies []string
		Dynamic      []string
		Optional     map[string]any `toml:"optional-dependencies"`
	}
	Groups map[string]any `toml:"dependency-groups"`
	Tool   struct{ UV map[string]any }
}

// Plan holds a checked destination and the project snapshot used for execution.
type Plan struct {
	Output                      platform.FileOutput
	Overwrite                   bool
	source                      []byte
	name, version, input, value string
	program                     wrap.Program
	wheel                       wheel
}

var packageName = regexp.MustCompile("^[A-Za-z0-9]([A-Za-z0-9_.-]*[A-Za-z0-9])?$")

// Prepare checks the same inputs and output policy in both modes.
func Prepare(ctx context.Context, c provider.Call, m []byte) (Plan, *contract.Outcome) {
	p := Plan{program: wrap.Program{Name: "uv", Manifest: m, Timeout: 20 * time.Second, Env: environment()}}
	if _, failure := wrap.Check(ctx, c, p.program); failure != nil {
		return p, failure
	}
	bad := func() (Plan, *contract.Outcome) {
		o := provider.Fail(c, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil)
		return p, &o
	}
	if len(c.Args) == 0 {
		return bad()
	}
	path := c.Args[len(c.Args)-1]
	if path == "-" || path == "" {
		return bad()
	}
	p.input = "pyproject.toml"
	switch c.Path {
	case "uv pip compile":
		var ok bool
		p.wheel, ok = loadWheel(c.Args[0])
		if !ok || platform.CheckDistinctPaths(c.Args[0], path) != nil {
			return bad()
		}
	case "uv python pin":
		if len(c.Args) != 2 || !pin.MatchString(c.Args[0]) {
			return bad()
		}
		p.value = c.Args[0]
	case "uv inline add", "uv inline remove", "uv inline lock":
		if !p.prepareInline(c, path) {
			return bad()
		}
	case "uv init":
		if len(c.Args) != 2 || !packageName.MatchString(c.Args[0]) {
			return p, refusal(c, "UV_REQUIREMENT", "requirement-error")
		}
		p.name = normalize(c.Args[0])
	case "uv script":
		if !strings.HasSuffix(path, ".py") {
			return bad()
		}
	case "uv lock create", "uv bump", "uv add", "uv remove":
		src := "pyproject.toml"
		if c.Path == "uv add" || c.Path == "uv remove" {
			if len(c.Args) != 3 || !p.setEdit(c.Path, c.Args[1]) {
				return p, refusal(c, "UV_REQUIREMENT", "requirement-error")
			}
			src = c.Args[0]
		}
		if platform.CheckRegularInput(src) != nil || (platform.CheckDistinctPaths(src, path) != nil && (src != path || c.Path == "uv lock create")) {
			return bad()
		}
		b, err := os.ReadFile(src)
		var cfg project
		if err != nil || toml.Unmarshal(b, &cfg) != nil || !name.MatchString(cfg.Project.Name) || !version.MatchString(cfg.Project.Version) || len(cfg.Project.Dynamic) > 0 {
			_, issue := invalid(c)
			return p, issue
		}

		p.source = b
		p.name = cfg.Project.Name
		p.version = cfg.Project.Version
	default:
		return bad()
	}
	p.Output = platform.FileOutput{Path: path}
	if err := p.Output.Check(); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return bad()
		}
		p.Overwrite = true
		if c.Flags["force"] != "true" {
			if c.Flags["dry-run"] == "true" {
				c.Mode = contract.NonInteractive
			}
			if ok, o := provider.ConfirmOverwrite(ctx, c, path); !ok {
				return p, &o
			}
		}
		p.Output.Replace = true
		if p.Output.Check() != nil {
			return bad()
		}
	}
	return p, nil
}

// Save runs uv on private copies only and publishes a verified result.
func (p Plan) Save(ctx context.Context, c provider.Call) (int64, *contract.Outcome) {
	var problem *contract.Outcome
	var expected []byte
	size, err := p.Output.Publish(func(stage string) error {
		dir, err := os.MkdirTemp("", "uv-work-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		if p.source != nil {
			if err = os.WriteFile(filepath.Join(dir, p.input), p.source, 0o600); err != nil {
				return err
			}
		}
		args := []string{"--directory", dir, "--offline", "--no-config", "--no-python-downloads", "--no-cache"}
		file := p.input
		switch c.Path {
		case "uv init":
			args = append(args, "init", "--bare", "--no-workspace", "--no-pin-python", "--python", "3.12", "--name", p.name, ".")
		case "uv script":
			file = "script.py"
			args = append(args, "init", "--script", "--python", "3", file)
		case "uv add", "uv remove", "uv inline add", "uv inline remove":
			args = append(args, p.editArgs(c.Path)...)
		case "uv pip compile":
			file = "requirements.txt"
			if err := p.wheel.stage(dir); err != nil {
				return err
			}
			args = append(args, "pip", "compile", "requirements.in", "--generate-hashes", "--no-header", "--no-index", "--no-build", "--find-links", ".", "--python", "3", "--output-file", file)
		case "uv python pin":
			file = ".python-version"
			args = append(args, "python", "pin", "--no-project", p.value)
		case "uv inline lock":
			file = "script.py.lock"
			args = append(args, "lock", "--script", p.input, "--no-build", "--no-index", "--python", "3")
		case "uv bump":
			args = append(args, "version", "--bump", "patch", "--frozen")
		case "uv lock create":
			file = "uv.lock"
			args = append(args, "lock", "--no-build", "--no-sources", "--no-index", "--python", "3")
		}
		if c.Path == "uv lock create" || c.Path == "uv inline lock" {
			if err := stageWheels(dir); err != nil {
				return err
			}
			args = append(args, "--find-links", "wheels")
		}
		p.program.Args = args
		e, failure := wrap.Exec(ctx, c, p.program)
		if failure != nil {
			problem = failure
			return fs.ErrInvalid
		}
		if e.Exit != 0 {
			problem = upstream(c, e)
			return fs.ErrInvalid
		}
		expected, err = os.ReadFile(filepath.Join(dir, file))
		if c.Path == "uv script" {
			expected = bytes.Replace(expected, []byte("Hello from script.py!"), []byte("Hello!"), 1)
		}
		if err != nil || !p.valid(c.Path, expected) {
			return fs.ErrInvalid
		}
		return os.WriteFile(stage, expected, 0o600)
	}, func(r io.Reader) error {
		b, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(b, expected) {
			return fs.ErrInvalid
		}
		return nil
	})
	if problem != nil {
		return 0, problem
	}
	if err != nil {
		code := contract.Runtime
		if errors.Is(err, fs.ErrExist) || errors.Is(err, platform.ErrOutputChanged) {
			code = "UV_OUTPUT_CONFLICT"
		}
		o := provider.Fail(c, code, "uv.failed", "uv.retry", nil)
		return 0, &o
	}
	return size, nil
}

func (p Plan) valid(path string, b []byte) bool {
	switch path {
	case "uv add", "uv remove", "uv inline add", "uv inline remove":
		return p.edited(path, b)
	case "uv pip compile":
		return p.wheel.compiled(b)
	case "uv python pin":
		return string(b) == p.value+"\n"
	case "uv inline lock":
		var l struct {
			Version  int
			Requires string `toml:"requires-python"`
		}
		return toml.Unmarshal(b, &l) == nil && l.Version == 1 && l.Requires != ""
	case "uv script":
		return bytes.HasPrefix(b, []byte("# /// script\n# requires-python = ")) && bytes.Contains(b, []byte("# dependencies = []\n# ///\n")) && bytes.HasSuffix(b, []byte("def main() -> None:\n    print(\"Hello!\")\n\n\nif __name__ == \"__main__\":\n    main()\n"))
	case "uv lock create":
		var lock struct {
			Version int
			Package []struct{ Name, Version string }
		}
		if toml.Unmarshal(b, &lock) != nil || lock.Version != 1 {
			return false
		}
		for _, pkg := range lock.Package {
			if normalize(pkg.Name) == normalize(p.name) && pkg.Version == p.version {
				return true
			}
		}
		return false
	default:
		var cfg project
		if toml.Unmarshal(b, &cfg) != nil || cfg.Project.Name != p.name {
			return false
		}
		if path == "uv init" {
			return cfg.Project.Version == "0.1.0"
		}
		return version.MatchString(cfg.Project.Version) && cfg.Project.Version != p.version
	}
}
