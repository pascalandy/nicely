// Package client validates output from bounded offline uv probes.
package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var commands = map[string]string{
	"lock-check":                "lock --check --no-index --no-build --python 3",
	"workspace-metadata-script": "workspace metadata --frozen --script",
	"pip-tree":                  "pip tree",
	"pip-check":                 "pip check",
	"pip-list":                  "pip list --format json",
	"pip-freeze":                "pip freeze",
	"pip-show":                  "pip show",
	"python-find":               "python find --system",
	"python-list":               "python list --output-format json",
	"tree":                      "tree --frozen --universal",
	"workspace-list-scripts":    "workspace list --scripts",
	"version":                   "version --no-sync --output-format json",
	"self-version":              "self version --output-format json",
	"workspace-list":            "workspace list",
	"workspace-dir":             "workspace dir",
	"workspace-metadata":        "workspace metadata --frozen",
	"export":                    "export --frozen",
	"lock-check-exists":         "lock --check-exists",
	"cache-size":                "cache size",
	"tool-list":                 "tool list",
	"help":                      "help --no-pager",
	"generate-shell-completion": "generate-shell-completion bash",
	"auth-dir":                  "auth dir",
	"tool-dir":                  "tool dir",
	"python-dir":                "python dir",
	"cache-dir":                 "cache dir",
	"python-dir-bin":            "python dir --bin",
	"tool-dir-bin":              "tool dir --bin",
}

// Read accepts only fixed operations. No argument can select a script or backend.
func Read(ctx context.Context, call provider.Call, manifest []byte, job string) (any, *contract.Outcome) {
	p := wrap.Program{Name: "uv", Manifest: manifest, Timeout: 15 * time.Second, OutputLimit: 2 << 20, Env: environment()}
	if _, failure := wrap.Check(ctx, call, p); failure != nil {
		return nil, failure
	}
	if job == "tool-list" {
		text, _, issue := inspectTools(ctx, call, program(manifest), false)
		if issue != nil {
			return nil, issue
		}
		if text == "" {
			return []string{}, nil
		}
		return strings.Split(text, "\n"), nil
	}
	frozen := job == "tree" || job == "workspace-metadata" || job == "export" || job == "lock-check-exists"
	if job == "workspace-list-scripts" || frozen || job == "version" || job == "workspace-list" || job == "workspace-dir" {
		if platform.CheckRegularInput("pyproject.toml") != nil || (frozen && platform.CheckRegularInput("uv.lock") != nil) {
			return invalid(call)
		}
	}
	p.Args = append([]string{"--offline", "--no-config", "--no-python-downloads", "--color", "never"}, strings.Fields(commands[job])...)
	if job == "pip-tree" || job == "pip-check" {
		return inspectSite(ctx, call, p, job)
	}
	// Even frozen metadata and lock checks may probe a project-controlled interpreter.
	if job == "workspace-metadata" || job == "workspace-metadata-script" || job == "lock-check" {
		dir, err := os.MkdirTemp("", "uv-probe-")
		if err != nil {
			return nil, failed(call)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		p.Env["UV_PROJECT_ENVIRONMENT"] = dir + "/env"
	}
	if job == "workspace-metadata-script" {
		if len(call.Args) != 1 || platform.CheckRegularInput(call.Args[0]) != nil || platform.CheckRegularInput(call.Args[0]+".lock") != nil {
			return invalid(call)
		}
		p.Args = append(p.Args, platform.FileArg(call.Args[0]))
	}
	if job == "lock-check" {
		if st, err := os.Stat("wheels"); err == nil && st.IsDir() {
			p.Args = append(p.Args, "--find-links", "wheels")
		}
		if !standalone() {
			return invalid(call)
		}
	}
	if job == "pip-list" || job == "pip-freeze" || job == "pip-show" {
		if len(call.Args) < 1 {
			return invalid(call)
		}
		info, err := os.Stat(call.Args[0])
		if err != nil || !info.IsDir() {
			o := provider.Fail(call, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil)
			return nil, &o
		}
		p.Args = append(p.Args, "--system", "--target", platform.FileArg(call.Args[0]))
		if job == "pip-show" {
			if len(call.Args) != 2 || !name.MatchString(call.Args[1]) {
				o := provider.Fail(call, "UV_INVALID_PATH", "uv.bad", "uv.fix", nil)
				return nil, &o
			}
			p.Args = append(p.Args, call.Args[1])
		}
	}
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, problem
	}
	if e.Exit != 0 {
		return nil, upstream(call, e)
	}
	v := decode(job, e.Stdout, string(e.Stderr))
	if v == nil {
		o := e.Malformed()
		return nil, &o
	}
	return v, nil
}

func invalid(call provider.Call) (any, *contract.Outcome) {
	o := provider.Fail(call, "UV_INVALID_PROJECT", "uv.invalid", "uv.hint", nil)
	return nil, &o
}

var (
	name    = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]*$")
	version = regexp.MustCompile("^[0-9][a-zA-Z0-9.!+_-]*$")
)

func decode(job string, b []byte, diagnostic string) any {
	s := strings.TrimSuffix(string(b), "\n")
	switch job {
	case "pip-list", "python-list":
		var items []map[string]any
		if json.Unmarshal(b, &items) != nil || items == nil || job == "python-list" && len(items) == 0 {
			return nil
		}
		for _, item := range items {
			v, _ := item["version"].(string)
			key := "name"
			if job == "python-list" {
				key = "key"
			}
			n, _ := item[key].(string)
			if n == "" || !version.MatchString(v) {
				return nil
			}
		}
		return items
	case "pip-freeze":
		if s == "" && strings.Contains(diagnostic, "Using Python") {
			return ""
		}
		if strings.Contains(s, "==") || strings.Contains(s, " @ ") {
			return s
		}
	case "pip-show":
		if strings.HasPrefix(s, "Name: ") && strings.Contains(s, "\nVersion: ") && strings.Contains(s, "\nLocation: ") {
			return s
		}
	case "lock-check":
		if s == "" && strings.Contains(diagnostic, "Resolved ") && strings.Contains(diagnostic, " package") {
			return true
		}
	case "pip-check":
		if strings.Contains(diagnostic, "All installed packages are compatible") {
			return true
		}
	case "tree", "pip-tree":
		if strings.Contains(s, " v") {
			return s
		}
	case "workspace-list-scripts":
		if s == "" && strings.Contains(diagnostic, "--scripts") {
			return ""
		}
		if strings.HasSuffix(s, ".py") {
			return s
		}
	case "version", "self-version":
		var v struct {
			Name    string `json:"package_name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(b, &v) == nil && name.MatchString(v.Name) && version.MatchString(v.Version) && (job != "self-version" || v.Name == "uv") {
			return v.Version
		}
	case "cache-size":
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n >= 0 {
			return n
		}
	case "workspace-list":
		lines := strings.Split(s, "\n")
		for _, line := range lines {
			if !name.MatchString(line) {
				return nil
			}
		}
		return lines
	case "workspace-metadata", "workspace-metadata-script":
		var m map[string]any
		if json.Unmarshal(b, &m) != nil {
			return nil
		}
		root, _ := m["workspace_root"].(string)
		_, members := m["members"].([]any)
		_, resolution := m["resolution"].(map[string]any)
		if job == "workspace-metadata-script" {
			_, members = m["script"].(map[string]any)
		}
		if filepath.IsAbs(root) && members && resolution {
			return m
		}
	case "lock-check-exists":
		if s == "" && strings.Contains(diagnostic, "only checked for validity") {
			return true
		}
	case "export":
		if strings.HasPrefix(s, "# This file was autogenerated by uv via the following command:\n# ") {
			return s
		}
	case "help":
		if strings.Contains(s, "Usage: uv ") && strings.Contains(s, "Commands:") {
			return s
		}
	case "generate-shell-completion":
		if strings.HasPrefix(s, "_uv() {") && strings.HasSuffix(s, "\nfi") {
			return s
		}
	case "tool-list":
		if s == "" && strings.TrimSpace(diagnostic) == "No tools installed" {
			return []string{}
		}
		if strings.Contains(s, " v") && strings.Contains(s, "\n- ") {
			return strings.Split(s, "\n")
		}
	default:
		if filepath.IsAbs(s) && !strings.ContainsAny(s, "\r\n") {
			return s
		}
	}
	return nil
}

// Keep location overrides, while preventing shell defaults from selecting different work.
func environment() map[string]string {
	env := map[string]string{"LC_ALL": "C", "VIRTUAL_ENV": "", "CONDA_PREFIX": "", "PYTHONPATH": "", "PYTHONHOME": "", "PYTHONNOUSERSITE": "1"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "UV_") {
			switch key {
			case "UV_CACHE_DIR", "UV_TOOL_DIR", "UV_TOOL_BIN_DIR", "UV_PYTHON_INSTALL_DIR", "UV_PYTHON_BIN_DIR":
				continue
			}
			env[key] = ""
		}
	}
	env["UV_OFFLINE"] = "true"
	env["UV_PYTHON_DOWNLOADS"] = "never"
	env["UV_NO_BUILD"] = "true"
	env["UV_NO_PROGRESS"] = "true"
	return env
}
