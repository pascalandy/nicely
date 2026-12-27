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

// uv probes each tool's interpreter and locks its parent. Recreate only the
// receipt and package metadata with a fresh interpreter in a private folder.
func inspectTools(ctx context.Context, c provider.Call, p wrap.Program, outdated bool) (string, int, *contract.Outcome) {
	var source string
	if len(c.Args) == 1 {
		state, ok := localDirectory(c.Args[0])
		if !ok {
			return "", 0, badPath(c)
		}
		source = state + "/tools"
		if _, ok := localDirectory(source); !ok {
			return "", 0, badPath(c)
		}
	} else {
		probe := p
		probe.Args = append(probe.Args, "tool", "dir")
		e, issue := execute(ctx, c, probe)
		if issue != nil {
			return "", 0, issue
		}
		source = strings.TrimSpace(string(e.Stdout))
		if !filepath.IsAbs(source) {
			return "", 0, failed(c)
		}
	}
	entries, err := os.ReadDir(source)
	if err != nil && (!os.IsNotExist(err) || len(c.Args) != 0) {
		return "", 0, badPath(c)
	}
	tmp, err := os.MkdirTemp("", "uv-tools-")
	if err != nil {
		return "", 0, failed(c)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	p.Env["UV_TOOL_DIR"] = tmp + "/tools"
	p.Env["UV_TOOL_BIN_DIR"] = tmp + "/bin"
	size := 0
	for _, d := range entries {
		if strings.HasPrefix(d.Name(), ".") {
			continue
		}
		if !d.IsDir() || !packageName.MatchString(d.Name()) {
			return "", 0, badPath(c)
		}
		src := filepath.Join(source, d.Name())
		if !virtualEnvironment(src) {
			return "", 0, incomplete(c)
		}
		dest := tmp + "/tools/" + d.Name()
		probe := p
		probe.Args = append(probe.Args, "venv", "--no-project", "--no-cache", dest)
		if _, issue := execute(ctx, c, probe); issue != nil {
			return "", 0, issue
		}
		if !copyToolInfo(src, dest) || !launchers(src, dest+"/uv-receipt.toml") {
			return "", 0, incomplete(c)
		}
		size++
	}
	p.Args = append(p.Args, "tool", "list")
	e, issue := execute(ctx, c, p)
	if issue != nil {
		return "", 0, issue
	}
	list := strings.TrimSpace(string(e.Stdout))
	if !validToolList(list, string(e.Stderr), size) {
		return "", 0, failed(c)
	}
	if !outdated {
		return list, size, nil
	}
	p.Args = append(p.Args, "--outdated")
	e, issue = execute(ctx, c, p)
	if issue != nil {
		return "", 0, issue
	}
	return toolUpdates(c, e, size)
}

func validToolList(list, diagnostic string, size int) bool {
	if size == 0 {
		return list == "" && strings.TrimSpace(diagnostic) == "No tools installed"
	}
	return strings.TrimSpace(diagnostic) == "" && strings.Count(list, " v") == size && strings.Contains(list, "\n- ")
}

func toolUpdates(c provider.Call, e wrap.Ended, size int) (string, int, *contract.Outcome) {
	s := strings.TrimSpace(string(e.Stdout))
	diag := strings.TrimSpace(string(e.Stderr))
	if s == "" && ((size > 0 && diag == "") || (size == 0 && diag == "No tools installed")) {
		return "[]", 0, nil
	}
	n := strings.Count(s, "[latest: ")
	if diag != "" || n == 0 || n > size || strings.Count(s, " v") != n || !strings.Contains(s, "\n- ") {
		return "", 0, failed(c)
	}
	return s, n, nil
}

func copyToolInfo(src, dst string) bool {
	root, err := os.OpenRoot(src)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	copyFile := func(from, to string) bool {
		st, err := root.Lstat(from)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
			return false
		}
		data, err := root.ReadFile(from)
		return err == nil && len(data) > 0 && os.WriteFile(to, data, 0o600) == nil
	}
	if !copyFile("uv-receipt.toml", dst+"/uv-receipt.toml") {
		return false
	}
	sites, err := fs.Glob(root.FS(), "lib/python*/site-packages")
	targets, err2 := filepath.Glob(dst + "/lib/python*/site-packages")
	if err != nil || err2 != nil || len(sites) != 1 || len(targets) != 1 {
		return false
	}
	entries, err := fs.ReadDir(root.FS(), sites[0])
	if err != nil {
		return false
	}
	copied := false
	for _, d := range entries {
		if !strings.HasSuffix(d.Name(), ".dist-info") {
			continue
		}
		target := targets[0] + "/" + d.Name()
		if !d.IsDir() || os.Mkdir(target, 0o700) != nil || !copyFile(sites[0]+"/"+d.Name()+"/METADATA", target+"/METADATA") {
			return false
		}
		copied = true
	}
	return copied
}
