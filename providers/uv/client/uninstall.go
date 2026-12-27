package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Run uv only against a private copy of the recorded files. Never let a RECORD redirect removal.
func uninstall(ctx context.Context, c provider.Call, p wrap.Program) (Action, *contract.Outcome) {
	pkg := c.Args[0]
	dir, ok := localDirectory(c.Args[1])
	if !ok || !packageName.MatchString(pkg) || !noLinks(dir) {
		return Action{}, badPath(c)
	}
	stem := strings.ReplaceAll(normalize(pkg), "-", "_")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Action{}, badPath(c)
	}
	info := ""
	for _, d := range entries {
		if d.IsDir() && strings.HasPrefix(d.Name(), stem+"-") && strings.HasSuffix(d.Name(), ".dist-info") {
			if info != "" {
				return Action{}, badPath(c)
			}
			info = d.Name()
		}
	}
	if info == "" {
		return Action{}, refusal(c, "UV_NOT_FOUND", "not-found")
	}
	b, err := os.ReadFile(dir + "/" + info + "/RECORD")
	if err != nil {
		return Action{}, badPath(c)
	}
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil || len(rows) == 0 {
		return Action{}, badPath(c)
	}
	scripts := map[string]bool{}
	if data, err := os.ReadFile(dir + "/" + info + "/entry_points.txt"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			key, _, found := strings.Cut(line, "=")
			if found && packageName.MatchString(strings.TrimSpace(key)) {
				scripts["bin/"+strings.TrimSpace(key)] = true
			}
		}
	}
	words := []string{"uv", "pip", "uninstall", pkg, "--target", dir}
	files := map[string][]byte{}
	for _, row := range rows {
		if len(row) != 3 {
			return Action{}, badPath(c)
		}
		n := row[0]
		if !fs.ValidPath(n) || strings.Contains(n, "\\") || (!strings.HasPrefix(n, info+"/") && !strings.HasPrefix(n, stem+"/") && n != stem+".py" && !scripts[n]) {
			return Action{}, badPath(c)
		}
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return Action{}, badPath(c)
		}
		files[n] = data
		words = append(words, n)
	}
	if !bytes.Equal(files[info+"/RECORD"], b) || len(files[info+"/METADATA"]) == 0 {
		return Action{}, badPath(c)
	}
	return Action{Words: words, Output: dir, Apply: func() *contract.Outcome {
		tmp, err := os.MkdirTemp("", "uv-uninstall-")
		if err != nil {
			return failed(c)
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		for n, data := range files {
			path := filepath.Join(tmp, n)
			if os.MkdirAll(filepath.Dir(path), 0o700) != nil || os.WriteFile(path, data, 0o600) != nil {
				return failed(c)
			}
		}
		p.Args = append(p.Args, "pip", "uninstall", "--system", "--target", tmp, pkg)
		e, issue := execute(ctx, c, p)
		if issue != nil {
			return issue
		}
		if !strings.Contains(string(e.Stderr), "Uninstalled 1 package") || !noLinks(dir) {
			return failed(c)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return failed(c)
		}
		defer func() { _ = root.Close() }()
		for n, data := range files {
			if _, err := os.Lstat(filepath.Join(tmp, n)); !os.IsNotExist(err) {
				return failed(c)
			}
			got, err := root.ReadFile(n)
			if err != nil || !bytes.Equal(got, data) {
				return failed(c)
			}
		}
		for n := range files {
			if root.Remove(n) != nil {
				return failed(c)
			}
		}
		if err := root.Remove(info); err != nil {
			return failed(c)
		}
		return nil
	}}, nil
}
