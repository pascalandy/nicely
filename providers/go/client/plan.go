// Package client prepares isolated Go invocations and publishes new project trees.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Operation contains fixed words and the allowed operands, never arbitrary flags.
type Operation struct {
	Words string
	Input string
	Value string
	Write bool
}

// Plan holds the checked source, separate output and Go arguments.
type Plan struct {
	Operation
	Source, Output, Parent string
	program                wrap.Program
}

func fail(c provider.Call, code contract.Code, key string) *contract.Outcome {
	o := provider.Fail(c, code, "go."+key, "go."+key+"-hint", nil)
	return &o
}

func invalid(c provider.Call) *contract.Outcome  { return fail(c, "GO_INVALID_INPUT", "invalid") }
func occupied(c provider.Call) *contract.Outcome { return fail(c, "GO_OCCUPIED", "occupied") }

func validTree(root string) bool {
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() {
		return false
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		return platform.CheckRegularInput(path)
	}) == nil
}

// Prepare checks all operands and the dependency before a dry run or execution.
func (op Operation) Prepare(ctx context.Context, c provider.Call, m []byte) (Plan, *contract.Outcome) {
	p := Plan{Operation: op, program: wrap.Program{Name: "go", Manifest: m, Timeout: 110 * time.Second}}
	probeDir, err := os.MkdirTemp("", "ncly-go-probe-")
	if err != nil {
		return p, failed(c)
	}
	defer func() { _ = os.RemoveAll(probeDir) }()
	probe := p.program
	probe.Env = environment(probeDir)
	found, issue := wrap.Check(ctx, c, probe)
	if issue != nil {
		return p, issue
	}
	if op.Words == "bug" {
		p.Source = found.Path
	}
	args := c.Args
	if op.Input != "" {
		if len(args) == 0 || args[0] == "-" {
			return p, invalid(c)
		}
		p.Source, args = args[0], args[1:]
		if op.Input == "binary" {
			if p.Source == "toolchain" {
				p.Source = found.Path
			}
			if platform.CheckRegularInput(p.Source) != nil {
				return p, invalid(c)
			}
		} else if !validTree(p.Source) {
			return p, invalid(c)
		}
	}
	words := strings.Fields(op.Words)
	if op.Value != "" {
		if len(args) == 0 || !validValue(op.Value, args[0]) {
			return p, invalid(c)
		}
		words[len(words)-1] = strings.ReplaceAll(words[len(words)-1], "{}", args[0])
		args = args[1:]
	}
	p.program.Args = words
	if op.Write {
		if len(args) != 1 || args[0] == "-" {
			return p, invalid(c)
		}
		p.Output, args = args[0], args[1:]
		parent, name := filepath.Split(p.Output)
		if parent == "" {
			parent = "./"
		}
		if name == "" || name == "." || name == ".." {
			return p, invalid(c)
		}
		if _, err := os.Lstat(p.Output); err == nil {
			return p, occupied(c)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return p, invalid(c)
		}
		st, err := os.Stat(parent)
		if err != nil || !st.IsDir() || within(p.Source, parent) {
			return p, invalid(c)
		}
		p.Parent = parent
		if op.Words == "mod download -json {}" {
			for _, name := range []string{"module.zip", "module.mod", "module.info"} {
				if _, err := os.Lstat(p.Source + "/" + name); !errors.Is(err, fs.ErrNotExist) {
					return p, occupied(c)
				}
			}
		}
		reserved := map[string]string{"install .": "bin", "build -o program .": "program", "test -c -o tests .": "tests", "mod init {}": "go.mod", "work init {}": "go.work", "telemetry on": "mode", "telemetry off": "mode", "telemetry local": "mode"}
		if name := reserved[op.Words]; name != "" {
			if _, err := os.Lstat(p.Source + string(os.PathSeparator) + name); err == nil {
				return p, occupied(c)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return p, invalid(c)
			}
		}
	}
	if len(args) != 0 {
		return p, invalid(c)
	}
	return p, nil
}

func within(src, parent string) bool {
	s, err := os.Stat(src)
	if err != nil {
		return true
	}
	dir, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return true
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return true
	}
	for {
		st, err := os.Stat(dir)
		if err != nil || os.SameFile(s, st) {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

func validValue(kind, v string) bool {
	if v == "" || strings.HasPrefix(v, "-") || strings.ContainsAny(v, "\\\x00\r\n\t ") || strings.Contains(v, "..") || strings.HasPrefix(v, "/") {
		return false
	}
	if kind == "toggle" {
		return v == "0" || v == "1"
	}
	return !strings.Contains(v, "=/") && (kind != "directory" || filepath.IsLocal(v))
}
