package client

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"github.com/pelletier/go-toml/v2"
)

// Action is a checked operation. Preparing one never executes the selected code.
type Action struct {
	Words  []string
	Output string
	Apply  func() *contract.Outcome
}

func badPath(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil)
	return &o
}

func failed(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.Runtime, "uv.failed", "uv.retry", nil)
	return &o
}

func program(m []byte) wrap.Program {
	return wrap.Program{Name: "uv", Manifest: m, Timeout: 30 * time.Second, Env: environment(), Args: []string{"--offline", "--no-config", "--no-python-downloads"}}
}

func execute(ctx context.Context, c provider.Call, p wrap.Program) (wrap.Ended, *contract.Outcome) {
	e, issue := wrap.Exec(ctx, c, p)
	if issue == nil && e.Exit != 0 {
		issue = upstream(c, e)
	}
	return e, issue
}

// PrepareAction resolves all operands before requesting execution consent.
func PrepareAction(ctx context.Context, c provider.Call, m []byte) (Action, *contract.Outcome) {
	p := program(m)
	if _, issue := wrap.Check(ctx, c, p); issue != nil {
		return Action{}, issue
	}
	if len(c.Args) == 0 {
		return Action{}, badPath(c)
	}
	input := c.Args[0]
	out := c.Args[len(c.Args)-1]
	build := strings.HasPrefix(c.Path, "uv build ")
	if !build && c.Path != "uv run" && c.Path != "uv tool run" {
		return managed(ctx, c, p)
	}
	if out == "" || out == "-" {
		return Action{}, badPath(c)
	}
	if _, err := os.Lstat(out); err == nil {
		return Action{}, refusal(c, "UV_OCCUPIED", "occupied")
	} else if !os.IsNotExist(err) {
		return Action{}, badPath(c)
	}
	parent, _ := filepath.Split(out)
	if parent == "" {
		parent = "./"
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return Action{}, badPath(c)
	}
	var backend string
	switch c.Path {
	case "uv run":
		if platform.CheckRegularInput(input) != nil || !strings.HasSuffix(input, ".py") {
			return Action{}, badPath(c)
		}
		p.Args = append(p.Args, "run", "--no-project", "--no-env-file", "--no-index", "--no-build", "--", "python", "-I", "-S", platform.FileArg(input))
	case "uv tool run":
		if len(c.Args) != 3 || !packageName.MatchString(c.Args[1]) || platform.CheckRegularInput(input) != nil || !strings.HasSuffix(input, ".whl") {
			return Action{}, badPath(c)
		}
		p.Args = append(p.Args, "tool", "run", "--no-index", "--no-build", "--no-env-file", "--from", platform.FileArg(input), "--", c.Args[1])
	default:
		path := input + "/pyproject.toml"
		if platform.CheckRegularInput(path) != nil {
			return Action{}, badPath(c)
		}
		b, err := os.ReadFile(path)
		var project struct {
			Build struct {
				Backend string `toml:"build-backend"`
			} `toml:"build-system"`
		}
		if err != nil || toml.Unmarshal(b, &project) != nil || project.Build.Backend == "" {
			_, issue := invalid(c)
			return Action{}, issue
		}
		backend = project.Build.Backend
		delete(p.Env, "UV_NO_BUILD")
		p.Env["PYTHONDONTWRITEBYTECODE"] = "1"
		p.Args = append(p.Args, "build", "--no-index", "--no-build-isolation")
		if c.Path != "uv build all" {
			p.Args = append(p.Args, "--"+strings.TrimPrefix(c.Path, "uv build "))
		}
		p.Args = append(p.Args, platform.FileArg(input))
	}
	a := Action{Words: append([]string{"uv"}, p.Args...), Output: out}
	if build {
		a.Words = append(a.Words, "--out-dir", out, "backend", backend)
		a.Apply = func() *contract.Outcome {
			tmp, err := os.MkdirTemp(parent, ".ncly-build-")
			if err != nil {
				return failed(c)
			}
			defer func() { _ = os.RemoveAll(tmp) }()
			p.Args = append(p.Args, "--out-dir", platform.FileArg(tmp))
			if _, issue := execute(ctx, c, p); issue != nil {
				return issue
			}
			if !archives(tmp, c.Path) || restrictTree(tmp) != nil || publishDirectory(tmp, out) != nil {
				return failed(c)
			}
			return nil
		}
	} else {
		a.Apply = func() *contract.Outcome {
			e, issue := execute(ctx, c, p)
			if issue != nil {
				return issue
			}
			if len(bytes.TrimSpace(e.Stdout)) == 0 {
				o := e.Malformed()
				return &o
			}
			_, err := (platform.FileOutput{Path: out}).Publish(func(path string) error { return os.WriteFile(path, e.Stdout, 0o600) }, func(r io.Reader) error {
				b, err := io.ReadAll(r)
				if err != nil || !bytes.Equal(b, e.Stdout) {
					return fs.ErrInvalid
				}
				return nil
			})
			if err != nil {
				return failed(c)
			}
			return nil
		}
	}
	return a, nil
}
