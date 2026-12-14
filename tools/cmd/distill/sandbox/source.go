// Package sandbox builds independent author repositories from reviewed source files.
package sandbox

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type Trial struct {
	root, tool string
}

// Repo is for the coordinator. Authors must access this tree only through Run.
func (t *Trial) Repo() string { return filepath.Join(t.root, "work", "repo") }

const (
	agentSkill    = ".agents/skills/distill-a-provider/SKILL.md"
	prompt        = "docs/official-provider.md"
	providerSkill = "providers/skill/nicely-provider/SKILL.md"
)

func permitted(name string) bool {
	if !fs.ValidPath(name) || strings.Contains(strings.ToLower(name), "/.git") || strings.HasSuffix(name, "distillation-trials.md") {
		return false
	}
	switch name {
	case "AGENTS.md", "RULES.md", "justfile", "go.mod", "go.sum", "tools/go.mod", "tools/go.sum", "bin/just", "bin/yq", agentSkill, prompt,
		"docs/north-star/decisions/D083-official-and-custom-providers.md":
		return true
	}
	if filepath.Dir(name) == "tools/cmd/distill" {
		return strings.HasSuffix(name, ".go")
	}
	for _, dir := range []string{
		"cmd", "internal", "sdk", "template", "scripts", "vendor", "providers/skill",
		"docs/north-star/contract", "tools/vendor", "tools/cmd/plan", "tools/cmd/check",
	} {
		if strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	dir, _, _ := strings.Cut(strings.TrimPrefix(name, "tools/cmd/distill/"), "/")
	return strings.HasPrefix(name, "tools/cmd/distill/") && slices.Contains([]string{"access", "inventory", "records", "selection", "state", "workspace"}, dir)
}

// Supply standalone bin/just and bin/yq executables for Run. Neither goes into Git.
// Prepare copies only the coordinator's independently reviewed, SHA-256 pinned files.
// The coordinator owns the private parent and removes it after grading, including partial attempts.
// Review must exclude answers even from eligible source files. Never derive pins by walking a checkout.
func Prepare(parent, src, tool, jobs string, pins map[string][32]byte) (*Trial, error) {
	public := map[string]string{"qpdf": "qpdf", "curl": "curl", "magick": "imagemagick", "rg": "rg", "jq": "jq"}[tool]
	if public == "" || !filepath.IsAbs(parent) || strings.TrimSpace(jobs) == "" || strings.ContainsAny(jobs, "\r\n") {
		return nil, fmt.Errorf("invalid trial assignment")
	}
	source, err := os.OpenRoot(src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = source.Close() }()
	root, err := os.MkdirTemp(parent, "trial-")
	if err != nil {
		return nil, err
	}
	t := &Trial{root, tool}
	for _, name := range []string{agentSkill, prompt, providerSkill} {
		if _, ok := pins[name]; !ok {
			return nil, fmt.Errorf("missing trial input %q", name)
		}
	}
	for name, pin := range pins {
		if !permitted(name) {
			return nil, fmt.Errorf("forbidden trial input %q", name)
		}
		info, err := source.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected regular trial input %q", name)
		}
		data, err := source.ReadFile(name)
		if err != nil || sha256.Sum256(data) != pin {
			return nil, fmt.Errorf("trial input changed: %q", name)
		}
		if err := t.write(name, data, info.Mode()); err != nil {
			return nil, err
		}
	}
	if err := t.write("request.txt", []byte("Tool: "+tool+"\nJobs: "+jobs+"\n"), 0); err != nil {
		return nil, err
	}
	if err := t.write("docs/tool-graph/graph.toml", []byte("[tool."+public+"]\nkind='cli'\n"), 0); err != nil {
		return nil, err
	}
	for _, args := range [][]string{
		{"init", "--template=", "-b", "main"},
		{"init", "--template=", "--bare", "-b", "main", "../../origin.git"},
		{"remote", "add", "origin", "../../origin.git"},
		{"add", "--force", "."},
		{"-c", "user.name=Author", "-c", "user.email=author@example.com", "commit", "-m", "Trial source"},
		{"push", "-u", "origin", "main"},
	} {
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir = t.Repo()
		cmd.Env = environment
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("trial git %s: %w", args[0], err)
		}
	}
	return t, nil
}

var environment = []string{
	"PATH=/usr/bin:/bin", "HOME=/dev/null", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	"GIT_ALLOW_PROTOCOL=file", "GIT_TERMINAL_PROMPT=0", "GOPROXY=off", "GOTOOLCHAIN=local",
}

func (t *Trial) write(name string, data []byte, mode fs.FileMode) error {
	path := filepath.Join(t.Repo(), name)
	if strings.HasPrefix(name, "bin/") {
		path = filepath.Join(t.root, name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600|mode&0o100)
}
