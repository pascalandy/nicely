package client

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func managed(ctx context.Context, c provider.Call, p wrap.Program) (Action, *contract.Outcome) {
	switch c.Path {
	case "uv python uninstall":
		return pythonUninstall(ctx, c, p)
	case "uv pip uninstall":
		return uninstall(ctx, c, p)
	case "uv cache clean", "uv cache prune":
		return cacheAction(ctx, c, p)
	case "uv python update-shell", "uv tool update-shell":
		return shellAction(ctx, c, p)
	}
	return Action{}, badPath(c)
}

var shellSafe = regexp.MustCompile(`^[/a-zA-Z0-9_. +-]+$`)

func shellAction(ctx context.Context, c provider.Call, p wrap.Program) (Action, *contract.Outcome) {
	bin, ok := localDirectory(c.Args[0])
	if !ok || !shellSafe.MatchString(bin) {
		return Action{}, badPath(c)
	}
	path := c.Args[1]
	out := platform.FileOutput{Path: path}
	var old []byte
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() || st.Size() > 1<<20 {
			return Action{}, badPath(c)
		}
		old, err = os.ReadFile(path)
		if err != nil {
			return Action{}, badPath(c)
		}
		out.Replace = true
	}
	if out.Check() != nil {
		return Action{}, badPath(c)
	}
	line := "export PATH=\"" + bin + ":$PATH\""
	if bytes.Contains(old, []byte(line)) {
		return Action{}, refusal(c, "UV_OCCUPIED", "occupied")
	}
	group := strings.Fields(c.Path)[1]
	return Action{Words: []string{"uv", group, "update-shell", path, line}, Output: path, Apply: func() *contract.Outcome {
		dir, err := os.MkdirTemp("", "uv-shell-")
		if err != nil {
			return failed(c)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		p.Env["HOME"] = dir
		p.Env["SHELL"] = "/bin/bash"
		p.Env["XDG_CONFIG_HOME"] = dir
		p.Env["UV_"+strings.ToUpper(group)+"_BIN_DIR"] = bin
		p.Args = append(p.Args, group, "update-shell")
		if _, issue := execute(ctx, c, p); issue != nil {
			return issue
		}
		snippet, err := os.ReadFile(dir + "/.bashrc")
		if err != nil || strings.TrimSpace(string(snippet)) != "# uv\n"+line {
			return failed(c)
		}
		next := append(bytes.Clone(old), '\n')
		next = append(next, snippet...)
		_, err = out.Publish(func(stage string) error {
			if out.Replace {
				current, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(current, old) {
					return platform.ErrOutputChanged
				}
			}
			return os.WriteFile(stage, next, 0o600)
		}, func(r io.Reader) error {
			b, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(b, next) {
				return fs.ErrInvalid
			}
			return nil
		})
		if err != nil {
			return failed(c)
		}
		return nil
	}}, nil
}

func noLinks(root string) bool {
	return filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || (!d.IsDir() && !d.Type().IsRegular()) {
			return fs.ErrInvalid
		}
		return nil
	}) == nil
}

func cacheAction(ctx context.Context, c provider.Call, p wrap.Program) (Action, *contract.Outcome) {
	dir, ok := localDirectory(c.Args[0])
	if !ok || !cacheLinks(dir) {
		return Action{}, badPath(c)
	}
	tag, err := os.ReadFile(dir + "/CACHEDIR.TAG")
	if err != nil || string(tag) != "Signature: 8a477f597d28d172789f06886806bc55" {
		return Action{}, badPath(c)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Action{}, badPath(c)
	}
	verb := strings.Fields(c.Path)[2]
	words := []string{"uv", "cache", verb, dir}
	for _, entry := range entries {
		n := entry.Name()
		if n != "CACHEDIR.TAG" && n != ".lock" && n != ".gitignore" && !cacheEntry.MatchString(n) {
			return Action{}, badPath(c)
		}
		words = append(words, n)
	}
	return Action{Words: words, Output: dir, Apply: func() *contract.Outcome {
		if !cacheLinks(dir) {
			return badPath(c)
		}
		p.Env["UV_CACHE_DIR"] = dir
		p.Args = append(p.Args, "cache", verb)
		e, issue := execute(ctx, c, p)
		if issue != nil {
			return issue
		}
		if !strings.Contains(string(e.Stderr), "Removed ") {
			return failed(c)
		}
		if verb == "clean" {
			if after, err := os.ReadDir(dir); err != nil && !os.IsNotExist(err) || len(after) > 1 || len(after) == 1 && after[0].Name() != ".lock" {
				return failed(c)
			}
		}
		return nil
	}}, nil
}

var cacheEntry = regexp.MustCompile(`^(archive|builds|environments|flat-index|git|interpreter|simple|sdists|wheels|binaries|bucket|resolver|metadata)-v[0-9]+$`)

// uv links cached wheels back to its archive bucket. Only those internal links are valid.
func cacheLinks(dir string) bool {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type().IsRegular() {
			return nil
		}
		if d.Type()&fs.ModeSymlink == 0 || !strings.HasPrefix(path, dir+"/wheels-v") {
			return fs.ErrInvalid
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil || !strings.HasPrefix(real, dir+"/archive-v") {
			return fs.ErrInvalid
		}
		return nil
	}) == nil
}
