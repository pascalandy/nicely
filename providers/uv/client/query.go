package client

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Query compares the caller's selected state against local metadata only.
func Query(ctx context.Context, c provider.Call, m []byte) (string, int, *contract.Outcome) {
	p := program(m)
	if _, issue := wrap.Check(ctx, c, p); issue != nil {
		return "", 0, issue
	}
	for _, arg := range c.Args {
		if st, err := os.Stat(arg); err != nil || !st.IsDir() {
			return "", 0, badPath(c)
		}
	}
	switch c.Path {
	case "uv environment check":
		if platform.CheckRegularInput("pyproject.toml") != nil || platform.CheckRegularInput("uv.lock") != nil {
			return "", 0, badPath(c)
		}
		_, issue := inspectSite(ctx, c, p, "sync-check")
		if issue != nil {
			return "", 0, issue
		}
		return "true", 1, nil
	case "uv pip outdated":
		p.Args = append(p.Args, "pip", "list", "--system", "--target", platform.FileArg(c.Args[0]), "--outdated", "--format", "json", "--no-index", "--find-links", platform.FileArg(c.Args[1]))
	case "uv tool outdated":
		return inspectTools(ctx, c, p, true)
	case "uv outdated":
		project := "."
		if len(c.Args) == 2 {
			var ok bool
			project, ok = localDirectory(c.Args[1])
			if !ok {
				return "", 0, badPath(c)
			}
			p.Args = append(p.Args, "--directory", project)
		}
		lockPath := filepath.Join(project, "uv.lock")
		if platform.CheckRegularInput(lockPath) != nil {
			return "", 0, badPath(c)
		}
		dir, ok := localDirectory(c.Args[0])
		if !ok {
			return "", 0, badPath(c)
		}
		p.Args = append(p.Args, "tree", "--universal", "--frozen")
		if indexes, _ := filepath.Glob(filepath.Join(dir, "*", "index.html")); len(indexes) > 0 {
			p.Args = append(p.Args, "--outdated", "--default-index", (&url.URL{Scheme: "file", Path: dir + "/"}).String())
		} else {
			return flatTree(ctx, c, p, dir, lockPath)
		}
	default:
		return "", 0, badPath(c)
	}
	e, issue := execute(ctx, c, p)
	if issue != nil {
		return "", 0, issue
	}
	s := strings.TrimSpace(string(e.Stdout))
	if c.Path == "uv pip outdated" {
		var items []struct {
			Name, Version string
			Latest        string `json:"latest_version"`
		}
		if json.Unmarshal(e.Stdout, &items) == nil && items != nil {
			for _, i := range items {
				if i.Name == "" || i.Version == "" || i.Latest == "" {
					o := e.Malformed()
					return "", 0, &o
				}
			}
			return s, len(items), nil
		}
	} else if strings.Contains(s, " v") {
		return s, strings.Count(s, "latest:"), nil
	}
	o := e.Malformed()
	return "", 0, &o
}

// Never silently clean a symlink followed by a parent component.
func localDirectory(path string) (string, bool) {
	if strings.Contains(path, "://") || strings.Contains("/"+path+"/", "/../") {
		return "", false
	}
	abs, err := filepath.Abs(path)
	if err != nil || abs == "/" {
		return "", false
	}
	abs = platform.SystemPath(abs)
	real, err := filepath.EvalSymlinks(abs)
	st, statErr := os.Stat(abs)
	return abs, err == nil && real == abs && statErr == nil && st.IsDir()
}

// uv tree ignores --find-links for locked flat registries. Ask uv pip to
// compare just the locked registry versions, without installing a wheel.
func flatTree(ctx context.Context, c provider.Call, p wrap.Program, dir, lockPath string) (string, int, *contract.Outcome) {
	e, issue := execute(ctx, c, p)
	if issue != nil {
		return "", 0, issue
	}
	tree := strings.TrimSpace(string(e.Stdout))
	var lock struct {
		Package []struct {
			Name, Version string
			Source        struct{ Registry string }
		}
	}
	b, err := os.ReadFile(lockPath)
	if err != nil || toml.Unmarshal(b, &lock) != nil || len(lock.Package) == 0 || !strings.Contains(tree, " v") {
		return "", 0, failed(c)
	}
	site, err := os.MkdirTemp("", "uv-locked-")
	if err != nil {
		return "", 0, failed(c)
	}
	defer func() { _ = os.RemoveAll(site) }()
	seen := map[string]bool{}
	for _, pkg := range lock.Package {
		if pkg.Source.Registry == "" {
			continue
		}
		if !packageName.MatchString(pkg.Name) || !version.MatchString(pkg.Version) || seen[pkg.Name] {
			return "", 0, badPath(c)
		}
		seen[pkg.Name] = true
		path := filepath.Join(site, strings.ReplaceAll(pkg.Name, "-", "_")+"-"+pkg.Version+".dist-info")
		data := "Metadata-Version: 2.1\nName: " + pkg.Name + "\nVersion: " + pkg.Version + "\n"
		if os.Mkdir(path, 0o700) != nil || os.WriteFile(path+"/METADATA", []byte(data), 0o600) != nil {
			return "", 0, failed(c)
		}
	}
	if len(seen) == 0 {
		return tree, 0, nil
	}
	p.Args = []string{"--offline", "--no-config", "--no-python-downloads", "pip", "list", "--system", "--target", site, "--outdated", "--format", "json", "--no-index", "--find-links", dir}
	result, issue := execute(ctx, c, p)
	if issue != nil {
		return "", 0, issue
	}
	var items []struct {
		Name, Version string
		Latest        string `json:"latest_version"`
	}
	if json.Unmarshal(result.Stdout, &items) != nil || items == nil {
		return "", 0, failed(c)
	}
	count := 0
	for _, item := range items {
		if !seen[item.Name] || !version.MatchString(item.Latest) || !version.MatchString(item.Version) {
			return "", 0, failed(c)
		}
		var found bool
		tree, found = annotate(tree, item.Name, item.Version, item.Latest)
		if found {
			count++
		}
	}
	return tree, count, nil
}

func annotate(tree, name, current, latest string) (string, bool) {
	lines := strings.Split(tree, "\n")
	found := false
	key := name + " v" + current
	for i, line := range lines {
		body := strings.TrimLeft(line, " │├─└")
		if body == key || strings.HasPrefix(body, key+" ") {
			lines[i] = strings.Replace(line, key, key+" (latest: v"+latest+")", 1)
			found = true
		}
	}
	return strings.Join(lines, "\n"), found
}
