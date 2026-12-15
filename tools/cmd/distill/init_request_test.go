package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
)

func requestFixture(t *testing.T, tool, exe string) (string, InitOptions, string) {
	t.Helper()
	repo, o := initFixture(t, tool, exe)
	inv, err := os.ReadFile(filepath.Join(o.Input, "inventory.toml"))
	if err != nil {
		t.Fatal(err)
	}
	request := fmt.Sprintf("attempt='trial-a'\ntool=%q\njobs='Inspect and work locally'\ninventory_sha256=%q\ncommands=['local','inspect']\n", tool, digest(inv))
	return repo, o, request
}

func requestArgs(repo string, o InitOptions, request string) []string {
	return []string{"init", "jq", "--repo", repo, "--mode", "new", "--attempt", o.ID, "--workspace", o.Workspace, "--input", o.Input, "--request", request}
}

func TestInitIndependentRequest(t *testing.T) {
	repo, o, match := requestFixture(t, "jq", "jq")
	path := filepath.Join(filepath.Dir(repo), "match.toml")
	putInit(t, path, match)
	var out, diagnostic bytes.Buffer
	if code := run(requestArgs(repo, o, path), &out, &diagnostic); code != 0 {
		t.Fatalf("init exit %d: %s", code, &diagnostic)
	}
	var saved AttemptRecord
	if err := json.Unmarshal(out.Bytes(), &saved); err != nil || saved.SelectionSHA256 != o.SelectionSHA256 || saved.Grants != (AttemptRecord{}).Grants {
		t.Fatalf("unexpected record %s: %v", &out, err)
	}
	putInit(t, path, "changed")
	putInit(t, filepath.Join(o.Input, "selection.toml"), "changed")
	a, err := InitAttempt(repo, "jq", InitOptions{Mode: "restart", ID: o.ID, Workspace: o.Workspace})
	if err != nil || a.Record != saved {
		t.Fatalf("restart lost frozen decision: %v", err)
	}
}

func TestRequestMismatchBeforeCreation(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"foreign attempt", "trial-a", "another"},
		{"wrong tool", "jq", "curl"},
		{"wrong executable", "jq", "jq (curl)"},
		{"changed text", "Inspect", "inspect"},
		{"unsafe all", "Inspect and work locally", "all"},
		{"added command", "'local','inspect'", "'inspect'"},
		{"missing command", "'local','inspect'", "'inspect','local','third'"},
		{"duplicate", "'local','inspect'", "'local','inspect','local'"},
		{"no match", "'local','inspect'", ""},
		{"grants", "attempt=", "dependencies=true\nattempt="},
		{"wrong inventory", "inventory_sha256=", "inventory_sha256='bad'\nignored="},
		{"author input", "", ""},
		{"two authorities", "", ""},
		{"restart", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, o, match := requestFixture(t, "jq", "jq")
			path := filepath.Join(filepath.Dir(repo), "match.toml")
			if tc.name == "author input" {
				path = filepath.Join(o.Input, "match.toml")
			}
			putInit(t, path, strings.Replace(match, tc.old, tc.new, 1))
			args := requestArgs(repo, o, path)
			switch tc.name {
			case "two authorities":
				args = append(args, "--selection-sha256", o.SelectionSHA256)
			case "restart":
				args = append(args, "--mode", "restart")
			}
			var out, diagnostic bytes.Buffer
			if code := run(args, &out, &diagnostic); code == 0 || out.Len() != 0 || diagnostic.Len() == 0 {
				t.Fatalf("unexpected result %d %s %s", code, &out, &diagnostic)
			}
			if _, err := os.Lstat(o.Workspace); !os.IsNotExist(err) {
				t.Fatalf("workspace created: %v", err)
			}
		})
	}
}

func TestRequestInitialWave(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(string) string
		ok     bool
	}{
		{"qualified tool", func(s string) string { return s }, true},
		{"dropped command", func(s string) string { return strings.Replace(s, "'inspect','local'", "'inspect'", 1) }, false},
		{"second wave", func(s string) string {
			return strings.Replace(s, "'inspect','local'", "'inspect'", 1) + "[[waves]]\nid=2\nchosen='More'\nselected=['local']\n"
		}, false},
		{"replacement", func(s string) string {
			return strings.Replace(s, "[[waves]]", "previous_sha256='"+strings.Repeat("b", 64)+"'\napproval='OK'\n[[waves]]", 1)
		}, false},
		{"all", func(s string) string { return strings.ReplaceAll(s, "Inspect and work locally", "all") }, true},
		{"partial all", func(s string) string {
			return strings.Replace(strings.ReplaceAll(s, "Inspect and work locally", "all"), "'inspect','local'", "'inspect'", 1)
		}, false},
		{"stale inventory", func(s string) string { return s }, false},
		{"changed source", func(s string) string { return s }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, o, match := requestFixture(t, "imagemagick", "magick")
			match = strings.Replace(match, "imagemagick", "ImageMagick (magick)", 1)
			if tc.name == "all" || tc.name == "partial all" {
				match = strings.ReplaceAll(match, "Inspect and work locally", "all")
				match = strings.Replace(match, "'local','inspect'", "", 1)
			}
			p := filepath.Join(o.Input, "selection.toml")
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			putInit(t, p, tc.change(string(data)))
			if tc.name == "stale inventory" {
				i := strings.Index(match, "inventory_sha256=") + len("inventory_sha256=")
				match = match[:i] + quoteInit(strings.Repeat("c", 64)) + match[i+66:]
			}
			if tc.name == "changed source" {
				putInit(t, filepath.Join(o.Input, "source.txt"), "edited")
			}
			o.Request = filepath.Join(filepath.Dir(repo), "match.toml")
			putInit(t, o.Request, match)
			o.SelectionSHA256 = ""
			_, err = InitAttempt(repo, "magick", o)
			if (err == nil) != tc.ok {
				t.Fatalf("unexpected initialization: %v", err)
			}
			if !tc.ok {
				if _, err := os.Lstat(o.Workspace); !os.IsNotExist(err) {
					t.Fatalf("workspace created: %v", err)
				}
			}
		})
	}
}

func TestRequestInternalDependencies(t *testing.T) {
	inv := inventory.Inventory{Jobs: []inventory.Job{
		{ID: "extract", Class: "command", DependsOn: []string{"read"}},
		{ID: "read", Class: "internal", DependsOn: []string{"decode"}},
		{ID: "decode", Class: "internal"},
		{ID: "other", Class: "internal"},
		{ID: "excluded", Class: "command", Reason: "deprecated"},
	}}
	ids := []string{"extract", "read", "decode"}
	if err := matchCommands(inv, "Extract", []string{"extract"}, ids); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{"other", "excluded", "missing"} {
		if matchCommands(inv, "Extract", []string{"extract"}, append(ids, extra)) == nil {
			t.Fatalf("accepted unrelated job %s", extra)
		}
	}
	if matchCommands(inv, "Extract", []string{"extract"}, ids[:2]) == nil {
		t.Fatal("lost transitive dependency")
	}
	if matchCommands(inv, "Extract", []string{"read"}, ids[1:]) == nil {
		t.Fatal("internal job accepted as command")
	}
}

func TestRequestQualifiedInventory(t *testing.T) {
	for _, tc := range []struct {
		tool, public, exe, requested string
		ok                           bool
	}{
		{"ripgrep (rg)", "rg", "rg", "ripgrep (rg)", true},
		{"ImageMagick (magick)", "imagemagick", "magick", "ImageMagick (magick)", true},
		{"ripgrep (rg)", "rg", "rg", "ripgrep (rga)", false},
		{"ripgrep (rg)", "rg", "rg", "jq (rg)", false},
	} {
		t.Run(tc.requested, func(t *testing.T) {
			repo, o, match := requestFixture(t, tc.public, tc.exe)
			invPath := filepath.Join(o.Input, "inventory.toml")
			selPath := filepath.Join(o.Input, "selection.toml")
			inv, err := os.ReadFile(invPath)
			if err != nil {
				t.Fatal(err)
			}
			sel, err := os.ReadFile(selPath)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(inv), "requested="+quoteInit(tc.public), "requested="+quoteInit(tc.requested), 1)
			newHash := digest([]byte(changed))
			putInit(t, invPath, changed)
			putInit(t, selPath, strings.Replace(string(sel), digest(inv), newHash, 1))
			o.Request = filepath.Join(filepath.Dir(repo), "match.toml")
			match = strings.Replace(match, quoteInit(tc.public), quoteInit(tc.tool), 1)
			putInit(t, o.Request, strings.Replace(match, digest(inv), newHash, 1))
			o.SelectionSHA256 = ""
			a, err := InitAttempt(repo, tc.public, o)
			if tc.ok {
				if err != nil || a.Inventory.Tool.Requested != tc.requested {
					t.Fatalf("qualified inventory not preserved: %v", err)
				}
			} else if _, stat := os.Lstat(o.Workspace); err == nil || !os.IsNotExist(stat) {
				t.Fatalf("accepted a different tool or executable: %v", err)
			}
		})
	}
}
