package sandbox

import (
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixture(t *testing.T) (string, map[string][32]byte) {
	t.Helper()
	src := t.TempDir()
	pins := map[string][32]byte{}
	add := func(name string, data []byte) {
		put(t, filepath.Join(src, name), data)
		pins[name] = sha256.Sum256(data)
	}
	for _, name := range []string{"plan/qa.md", "tools/cmd/distill/fixtures/data.go", "providers/qpdf/solution.go", "sdk/other.go", ".git/config"} {
		put(t, filepath.Join(src, name), []byte("withheld"))
	}
	put(t, filepath.Join(src, "docs/tool-graph/graph.toml"), []byte("[tool.qpdf]\nkind='cli'\nprovider='qpdf'\n"))
	for _, name := range []string{agentSkill, providerSkill, "RULES.md", "providers/skill/nicely-provider/rules.md"} {
		add(name, read(t, "../../../../"+name))
	}
	// Keep the rules' local link targets without copying other providers or unrelated guides.
	add("providers/skill/nicely-provider/effects.md", []byte("## A new local file\n"))
	add("docs/north-star/contract/distillation-attempts.md", []byte("## Owned workspace and build\n"))
	add("docs/north-star/contract/test-kit.md", []byte("## Direct handler tests\n"))
	add("docs/north-star/contract/operations.md", []byte("# Operations\n"))
	// Keep the real prompt and its local instructions, without grants, remote checkout or publication.
	intro, body, _ := strings.Cut(string(read(t, "../../../../"+prompt)), "## The prompt")
	text := intro + "## The prompt\n\nUse the [request](../request.txt) and [rules](../RULES.md). Work offline in this copy only.\n"
	for line := range strings.Lines(body) {
		if strings.Contains(line, "distill-a-provider") || strings.Contains(line, "origin/main") || strings.Contains(line, providerSkill) {
			text += line
		}
	}
	add(prompt, []byte(text))
	const decision = "docs/north-star/decisions/D083-official-and-custom-providers.md"
	kinds, _, _ := strings.Cut(string(read(t, "../../../../"+decision)), "\n4. ")
	add(decision, []byte(kinds))
	const prerequisites = "providers/skill/nicely-provider/prerequisites.md"
	_, tools, _ := strings.Cut(string(read(t, "../../../../"+prerequisites)), "## The tools of the steps")
	tools, _, _ = strings.Cut(tools, "## Access")
	add(prerequisites, []byte("# The tools of the steps"+tools))
	return src, pins
}

func command(t *testing.T, dir, want string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = environment
	if args[0] != "git" {
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	}
	out, err := cmd.CombinedOutput()
	if (err == nil) != (want == "") || !strings.Contains(string(out), want) {
		t.Fatalf("%s: %v: %s", args[0], err, out)
	}
	return strings.TrimSpace(string(out))
}

const linkTest = `package main

import "testing"

// Exercise the repository's own checker against the trial tree, including hidden skills.
func TestTrialLinks(t *testing.T) {
	problems, err := checkDocs("../../..", nil, claims{})
	if err != nil || len(problems) > 0 {
		t.Fatalf("trial links: %v %v", problems, err)
	}
}
`

func TestSanitizedOrigins(t *testing.T) {
	src, pins := fixture(t)
	names, err := filepath.Glob("../../plan/*.go")
	if err != nil {
		t.Fatal(err)
	}
	const checkFile = "tools/cmd/plan/links_test.go"
	put(t, filepath.Join(src, checkFile), []byte(linkTest))
	pins[checkFile] = sha256.Sum256([]byte(linkTest))
	for _, name := range append(names, "../../../go.mod", "../../../go.sum") {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data := read(t, name)
		name = "tools/cmd/plan/" + filepath.Base(name)
		if !strings.HasSuffix(name, ".go") {
			name = "tools/" + filepath.Base(name)
		}
		put(t, filepath.Join(src, name), data)
		pins[name] = sha256.Sum256(data)
	}
	check := func(repo, want string) {
		parent, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		command(t, "../../..", want, "go", "run", "-buildvcs=false", "./cmd/distill", "init", "qpdf", "--mode", "new", "--attempt", "probe", "--workspace", filepath.Join(parent, "probe"), "--repo", repo)
	}
	check(src, "already exists or is registered")
	parent := t.TempDir()
	for range 2 {
		trial, err := Prepare(parent, src, "qpdf", "Extract two pages", pins)
		if err != nil {
			t.Fatal(err)
		}
		repo := trial.Repo()
		check(repo, "supply --input")
		text := string(read(t, filepath.Join(repo, prompt)))
		if !strings.Contains(text, "[D083]") || !strings.Contains(text, "origin/main") || !strings.Contains(text, "providers/skill/nicely-provider/SKILL.md") || strings.Contains(text, "Consent:") || strings.Contains(text, "github.com") {
			t.Fatal("incomplete or unsafe author prompt")
		}
		git := func(args ...string) string { return command(t, repo, "", append([]string{"git"}, args...)...) }
		if git("ls-remote", "--heads", "origin") != git("rev-parse", "HEAD")+"\trefs/heads/main" ||
			git("rev-list", "--count", "--all") != "1" || git("status", "--porcelain") != "" {
			t.Fatal("expected a clean independent main")
		}
		for _, name := range []string{"providers/qpdf", "plan", "sdk/other.go", "tools/cmd/distill", "previous"} {
			if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
				t.Fatalf("unexpected %s: %v", name, err)
			}
		}
		if string(read(t, filepath.Join(repo, "request.txt"))) != "Tool: qpdf\nJobs: Extract two pages\n" {
			t.Fatal("unexpected request")
		}
		command(t, repo, "", "go", "-C", "tools", "test", "-buildvcs=false", "-count=1", "./cmd/plan")
		put(t, filepath.Join(repo, "previous"), []byte("other solution"))
	}
	check(src, "already exists or is registered")
}

func TestRejectUnapprovedSource(t *testing.T) {
	for _, name := range []string{"providers/qpdf/solution.go", "plan/qa.md", ".git/config", "tools/cmd/distill/fixtures/data.go", "sdk/../plan/qa.md", "sdk/other.go", "sdk/alias.go"} {
		src, pins := fixture(t)
		pins[name] = sha256.Sum256([]byte("withheld"))
		if name == "sdk/alias.go" {
			if err := os.Symlink("../plan/qa.md", filepath.Join(src, name)); err != nil {
				t.Fatal(err)
			}
		}
		if name == "sdk/other.go" {
			put(t, filepath.Join(src, name), []byte("changed"))
		}
		if _, err := Prepare(t.TempDir(), src, "qpdf", "Extract", pins); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
}
