package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// The trusted coordinator supplies the original request and its independent
// inventory match. Never use the author's selection as the expected job set.
func matchRequest(repo string, o InitOptions, identity inventory.Identity, inv inventory.Inventory, sel records.Selection) error {
	path, err := filepath.EvalSymlinks(o.Request)
	if err != nil || !filepath.IsAbs(path) || path != o.Request {
		return fmt.Errorf("--request requires an absolute, canonical coordinator file")
	}
	for _, dir := range []string{repo, o.Input} {
		base, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		base, err = filepath.EvalSymlinks(base)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(base, path)
		if err != nil || filepath.IsLocal(rel) {
			return fmt.Errorf("keep --request outside the checkout and input")
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("--request requires a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	r, ds := records.ParseTable(path, data)
	if len(ds) != 0 {
		return fmt.Errorf("request: %v", ds)
	}
	id := r.String("attempt", true)
	tool := r.String("tool", true)
	jobs := r.String("jobs", true)
	invHash := r.Hash("inventory_sha256", 64, true)
	commands := r.Strings("commands", true, true)
	if ds := r.Finish(); len(ds) != 0 {
		return fmt.Errorf("request: %v", ds)
	}
	name := strings.TrimSuffix(tool, " ("+identity.Executable+")")
	want, _, err := resolveTool(repo, name)
	if err != nil || id != o.ID || want.PublicName != identity.PublicName || want.Executable != identity.Executable {
		return fmt.Errorf("request: attempt or tool does not match")
	}
	if sel.Request != jobs || sel.InventorySHA256 != invHash || sel.PreviousSHA256 != "" || len(sel.Waves) != 1 || sel.Waves[0].ID != 1 {
		return fmt.Errorf("request: expected the original Jobs, matched inventory and one initial wave")
	}
	return matchCommands(inv, jobs, commands, sel.Waves[0].Selected)
}

// readScope has already verified coverage, exclusions, cycles and required
// internal jobs. A restricted request also forbids unrelated internal work.
func matchCommands(inv inventory.Inventory, request string, commands, selected []string) error {
	all := strings.TrimSpace(request) == "all"
	if all != (len(commands) == 0) {
		return fmt.Errorf("request: supply command IDs for a restricted request and none for all")
	}
	jobs := make(map[string]inventory.Job)
	for _, j := range inv.Jobs {
		if j.Reason == "excluded-by-human" {
			return fmt.Errorf("request: human exclusions need an independently pinned selection")
		}
		jobs[j.ID] = j
	}
	if all {
		return nil // Freeze requires every eligible job in the first wave.
	}
	expected := make(map[string]bool)
	visited := make(map[string]bool)
	var visit func(string)
	visit = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		if jobs[id].Class == "internal" {
			expected[id] = true
		}
		for _, dep := range jobs[id].DependsOn {
			visit(dep)
		}
	}
	for _, id := range commands {
		if jobs[id].Class != "command" || jobs[id].Reason != "" {
			return fmt.Errorf("request: %q is not an eligible command", id)
		}
		expected[id] = true
		visit(id)
	}
	for _, id := range selected {
		if !expected[id] {
			return fmt.Errorf("request: unexpected job %q", id)
		}
		delete(expected, id)
	}
	if len(expected) != 0 {
		return fmt.Errorf("request: selection omits a requested job")
	}
	return nil
}
