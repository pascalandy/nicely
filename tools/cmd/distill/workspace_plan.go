package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/status"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func loadWorkspace(tool, dir string, optionalPlan bool) (*Attempt, live.Binding, live.Plan, error) {
	a, err := LoadAttempt(dir, tool)
	if err != nil {
		return nil, live.Binding{}, live.Plan{}, err
	}
	b := live.Binding{
		Attempt: a.Record.ID, SelectionSHA256: a.Record.SelectionSHA256,
		Tool: a.Record.Tool, Executable: a.Record.Executable, Version: a.Inventory.Tool.Version,
		Coverage: a.Inventory.Coverage, Programs: a.Inventory.ProgramVersions(),
	}
	b.Repository, err = filepath.Abs("..")
	if err == nil {
		b.Repository, err = filepath.EvalSymlinks(b.Repository)
	}
	if err != nil {
		return nil, live.Binding{}, live.Plan{}, err
	}
	var p live.Plan
	settings := false
	err = readJSONFile(filepath.Join(a.Workspace.Dir(), "live.json"), &p)
	settings = err == nil
	if errors.Is(err, os.ErrNotExist) {
		p, err = defaultLivePlan(b)
		settings = err == nil
		if optionalPlan && err != nil {
			err = nil
		}
	}
	if err != nil {
		return nil, live.Binding{}, live.Plan{}, err
	}
	if settings {
		err = live.PinnedPlan(context.Background(), b.Repository, b.Tool, &p)
		if optionalPlan && err != nil {
			p.Cases, p.Fixtures, p.Models, p.Settings, p.SysFS, p.Limits, err = nil, nil, nil, nil, "", live.Limits{}, nil
		}
	}
	if err != nil {
		return nil, live.Binding{}, live.Plan{}, err
	}
	b.Required, err = live.Required(a.Inventory.Coverage, a.Frozen.Expected(0))
	if err != nil {
		return nil, live.Binding{}, live.Plan{}, err
	}
	p.Cases = live.Scoped(p.Cases, b.Required)
	return a, b, p, nil
}

func defaultLivePlan(b live.Binding) (live.Plan, error) {
	revBytes, err := exec.Command("git", "-C", b.Repository, "rev-parse", "HEAD").Output()
	if err != nil {
		return live.Plan{}, fmt.Errorf("resolve HEAD revision for default live plan: %w", err)
	}
	rev := strings.TrimSpace(string(revBytes))
	prog, err := exec.LookPath(b.Executable)
	if err != nil {
		return live.Plan{}, fmt.Errorf("locate %q on PATH for default live plan (or provide workspace live.json): %w", b.Executable, err)
	}
	programs := map[string]string{}
	for name := range b.Programs {
		if programs[name], err = exec.LookPath(name); err != nil {
			return live.Plan{}, fmt.Errorf("locate the second program %q on PATH for default live plan (or provide workspace live.json): %w", name, err)
		}
	}
	return live.Plan{
		Programs: programs,
		Build: workspace.Build{
			Revision: rev,
			Package:  "./providers/" + b.Tool + "/cmd/ncly-" + b.Tool,
			Name:     "ncly-" + b.Tool,
		},
		Program: prog,
	}, nil
}

func providerStatus(tool string, out io.Writer) error {
	if !records.IsID(tool) {
		return fmt.Errorf("specify a public provider name")
	}
	dir := filepath.Join("..", "providers", tool)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("no distillation records for %q", tool)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	pin, err := root.ReadFile("selection.sha256")
	if err != nil {
		return fmt.Errorf("selection.sha256: restore the frozen selection or specify --workspace")
	}
	var s status.Scope
	s.Inventory, s.Selection, s.Frozen, err = readScope(root.FS(), strings.TrimSpace(string(pin)))
	if err != nil {
		return err
	}
	if s.Inventory.Tool.PublicName != tool {
		return fmt.Errorf("inventory.toml: restore the public_name for %s", tool)
	}
	return s.Write(dir, out)
}
