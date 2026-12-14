package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
)

func TestAttemptBinding(t *testing.T) {
	repo, o := initFixture(t, "jq", "jq")
	graph := filepath.Join(repo, "docs/tool-graph/graph.toml")
	putInit(t, graph, "[tool.jq]\nkind='cli'\naliases=['json-filter']\n[tool.curl]\nkind='cli'\n")
	changeRequest := func(t *testing.T, name string) {
		t.Helper()
		file := filepath.Join(o.Input, "inventory.toml")
		inv, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		start := strings.Index(string(inv), "requested=")
		end := start + strings.IndexByte(string(inv[start:]), '\n')
		data := string(inv[:start]) + "requested=" + quoteInit(name) + string(inv[end:])
		putInit(t, file, data)
		file = filepath.Join(o.Input, "selection.toml")
		sel, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		updated := strings.Replace(string(sel), digest(inv), digest([]byte(data)), 1)
		putInit(t, file, updated)
		o.SelectionSHA256 = digest([]byte(updated))
	}
	t.Run("foreign request", func(t *testing.T) {
		changeRequest(t, "curl")
		bad := o
		bad.Workspace = filepath.Join(filepath.Dir(o.Workspace), "foreign")
		bad.ID = "foreign"
		_, err := InitAttempt(repo, "jq", bad)
		if _, stat := os.Lstat(bad.Workspace); err == nil || !errors.Is(stat, fs.ErrNotExist) {
			t.Fatal("foreign request created a workspace")
		}
	})
	changeRequest(t, "json-filter")
	if _, err := InitAttempt(repo, "json-filter", o); err != nil {
		t.Fatal(err)
	}
	t.Run("registered alias", func(t *testing.T) {
		for _, tool := range []string{"jq", "json-filter"} {
			if _, err := LoadAttempt(o.Workspace, tool); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("nested attempt", func(t *testing.T) {
		nested := o
		nested.ID = "nested"
		nested.Workspace = filepath.Join(o.Workspace, "target", "nested")
		_, err := InitAttempt(repo, "jq", nested)
		if _, stat := os.Lstat(nested.Workspace); err == nil || !errors.Is(stat, fs.ErrNotExist) {
			t.Fatal("nested workspace created")
		}
	})
	t.Run("changed pin", func(t *testing.T) {
		putInit(t, filepath.Join(o.Workspace, "records", "selection.sha256"), strings.Repeat("a", 64))
		if _, err := LoadAttempt(o.Workspace, "jq"); err == nil {
			t.Fatal("resumed a changed approval pin")
		}
	})
}

func TestInitIndependentActionsAndBindings(t *testing.T) {
	repo, o := initFixture(t, "jq", "jq")
	o.Grants = &access.Grants{ProductionRead: "https://example.com/report"}
	a, err := InitAttempt(repo, "jq", o)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CheckAction(access.Request{Action: access.ReadProduction, Target: o.Grants.ProductionRead}); err != nil {
		t.Fatal(err)
	}
	r := a.Record
	r.Grants = access.Grants{}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	putInit(t, filepath.Join(o.Workspace, attemptFile), string(data))
	a, err = LoadAttempt(o.Workspace, "jq")
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []access.Request{
		{Action: access.ReadProduction, Target: o.Grants.ProductionRead},
		{Action: access.InstallDependency, Target: "target/dependency"},
		{Action: access.Scratch, Target: "target/qa", Programs: []access.Program{{Path: "/missing/tool"}}},
		{Action: access.Scratch, Target: "target/qa", Fixtures: []string{"target/missing-data"}},
		{Action: access.WriteProduction, Target: o.Grants.ProductionRead},
		{Action: access.PaidCall, Target: o.Grants.ProductionRead},
		{Action: access.Publish, Target: "example.com"},
		{Action: access.InstallPermanent, Target: "/installation"},
	} {
		var block *access.Block
		if err := a.CheckAction(request); !errors.As(err, &block) {
			t.Fatalf("expected actionable block: %v", err)
		}
	}
	if err := a.CheckAction(access.Request{Action: access.Scratch, Target: "target/local"}); err != nil {
		t.Fatalf("independent work blocked: %v", err)
	}
	putInit(t, filepath.Join(o.Input, "selection.toml"), "changed approved input")
	if _, err := LoadAttempt(o.Workspace, "jq"); err != nil {
		t.Fatalf("attempt depends on mutable input: %v", err)
	}
	putInit(t, filepath.Join(o.Workspace, "records/selection.toml"), "changed frozen selection")
	if _, err := LoadAttempt(o.Workspace, "jq"); err == nil {
		t.Fatal("changed frozen scope resumed")
	}
}

func TestInitRecipe(t *testing.T) {
	repo, o := initFixture(t, "jq", "jq")
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(filepath.Dir(repo), "user-home")
	putInit(t, filepath.Join(home, ".config/nicely/sentinel"), "regular installation")
	before := treeInit(t, filepath.Join(home, ".config", "nicely"))
	args := []string{"--justfile", filepath.Join(root, "justfile"), "distill", "init", "jq", "--mode", "new", "--attempt", o.ID, "--workspace", o.Workspace, "--input", o.Input, "--selection-sha256", o.SelectionSHA256, "--repo", repo}
	command := exec.Command("just", args...)
	command.Dir = root
	moduleCache, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	// Keep the real command offline and point user paths at a disposable installation sentinel.
	command.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_DATA_HOME="+filepath.Join(home, ".data"), "GOMODCACHE="+strings.TrimSpace(string(moduleCache)), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("just distill init: %v\n%s", err, output)
	}
	t.Logf("just distill init jq: %s", output)
	args = []string{"--justfile", filepath.Join(root, "justfile"), "distill", "init", "jq", "--mode", "restart", "--attempt", o.ID, "--workspace", o.Workspace}
	command = exec.Command("just", args...)
	command.Dir = root
	output, err = command.CombinedOutput()
	if err != nil {
		t.Fatalf("just restart: %v\n%s", err, output)
	}
	if !reflect.DeepEqual(before, treeInit(t, filepath.Join(home, ".config", "nicely"))) {
		t.Fatal("regular installation changed")
	}
	a, err := LoadAttempt(o.Workspace, "jq")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Workspace.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(o.Workspace); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("attempt cleanup failed")
	}
	t.Log("restart preserved bindings; owned cleanup removed the attempt; installation sentinel unchanged")
}
