package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

const attemptFile = "attempt.json"

type InitOptions struct {
	Mode, ID, Workspace, Input, Jobs, SelectionSHA256 string
	Grants                                            *access.Grants
}

// AttemptRecord binds immutable intake decisions. Evidence files remain separate and survive restarts.
type AttemptRecord struct {
	Version         int           `json:"version"`
	ID              string        `json:"id"`
	Workspace       string        `json:"workspace"`
	Target          string        `json:"target"`
	Tool            string        `json:"tool"`
	Requested       string        `json:"requested"`
	Executable      string        `json:"executable"`
	Mode            string        `json:"mode"`
	SelectionSHA256 string        `json:"selection_sha256"`
	Grants          access.Grants `json:"grants"`
}

// Attempt exposes checked scope and owned paths to status and verify callers.
type Attempt struct {
	Record    AttemptRecord
	Workspace *workspace.Workspace
	Inventory inventory.Inventory
	Selection records.Selection
	Frozen    *selection.Frozen
}

// LoadAttempt performs no writes, program execution, installation, or network access.
func LoadAttempt(dir, tool string) (*Attempt, error) {
	var r AttemptRecord
	if err := readJSONFile(filepath.Join(dir, attemptFile), &r); err != nil {
		return nil, err
	}
	if r.Version != 1 || r.Workspace != dir || r.Target != filepath.Join(dir, "target") || !records.IsID(r.ID) || !slices.Contains([]string{"new", "extend", "refresh"}, r.Mode) {
		return nil, fmt.Errorf("%s: invalid attempt binding; restore the original record", attemptFile)
	}
	w, err := workspace.Open(dir, r.ID)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(filepath.Join(dir, "records"))
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("records: restore the attempt's owned record directory")
	}
	root, err := os.OpenRoot(filepath.Join(dir, "records"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	pin, err := root.ReadFile("selection.sha256")
	if err != nil || strings.TrimSpace(string(pin)) != r.SelectionSHA256 {
		return nil, fmt.Errorf("selection.sha256: restore the frozen fingerprint")
	}
	inv, sel, frozen, err := readScope(root.FS(), r.SelectionSHA256)
	if err != nil {
		return nil, err
	}
	aliases := append(toolAliases(r.Tool), r.Requested, inv.Tool.Requested)
	identity, ds := inventory.Resolve(tool, []inventory.Identity{{PublicName: r.Tool, Executable: r.Executable, Aliases: aliases}})
	if len(ds) != 0 || identity.PublicName != inv.Tool.PublicName || identity.Executable != inv.Tool.Executable {
		return nil, fmt.Errorf("%s: tool conflicts with the saved attempt", attemptFile)
	}
	return &Attempt{r, w, inv, sel, frozen}, nil
}

// CheckAction checks each job separately, so a blocked action does not stop independent work.
func (a *Attempt) CheckAction(request access.Request) error {
	current, err := LoadAttempt(a.Record.Workspace, a.Record.Tool)
	if err != nil {
		return err
	}
	if current.Record != a.Record {
		return fmt.Errorf("attempt binding changed; reload the saved attempt")
	}
	root, err := os.OpenRoot(current.Workspace.Dir())
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	request.Workspace = root
	if block := a.Record.Grants.Check(request); block != nil {
		return block
	}
	return nil
}

func InitAttempt(repo, tool string, options InitOptions) (*Attempt, error) {
	if options.ID == "" && options.Workspace != "" {
		options.ID = filepath.Base(options.Workspace)
	}
	if !slices.Contains([]string{"new", "restart", "extend", "refresh"}, options.Mode) || !records.IsID(options.ID) || !filepath.IsAbs(options.Workspace) || filepath.Clean(options.Workspace) != options.Workspace || filepath.Base(options.Workspace) != options.ID {
		return nil, fmt.Errorf("specify a valid mode, attempt ID, and absolute workspace ending in that ID")
	}
	if options.Mode == "restart" {
		a, err := LoadAttempt(options.Workspace, tool)
		if err != nil {
			return nil, err
		}
		if a.Record.ID != options.ID || options.Input != "" || options.Grants != nil || options.Jobs != "" || (options.SelectionSHA256 != "" && options.SelectionSHA256 != a.Record.SelectionSHA256) {
			return nil, fmt.Errorf("restart conflicts with saved bindings; omit new input, jobs, and grants")
		}
		return a, nil
	}
	identity, registered, err := resolveTool(repo, tool)
	if err != nil {
		return nil, err
	}
	_, err = os.Lstat(filepath.Join(repo, "providers", identity.PublicName))
	exists := err == nil || registered
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if options.Mode == "new" && exists {
		return nil, fmt.Errorf("provider %s already exists or is registered; choose restart, extend, or refresh explicitly", identity.PublicName)
	}
	if options.Mode != "new" && !exists {
		return nil, fmt.Errorf("%s requires an existing provider; use new for %s", options.Mode, identity.PublicName)
	}
	if _, err := os.Lstat(options.Workspace); !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("workspace already exists or cannot be checked: %s", options.Workspace)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(options.Workspace))
	if err != nil {
		return nil, err
	}
	if parent != filepath.Dir(options.Workspace) || strings.ContainsRune(options.Workspace, os.PathListSeparator) {
		return nil, fmt.Errorf("workspace must have an existing canonical parent")
	}
	if options.Input == "" {
		return nil, fmt.Errorf("supply --input before starting an attempt")
	}
	input, err := os.OpenRoot(options.Input)
	if err != nil {
		return nil, err
	}
	defer func() { _ = input.Close() }()
	if options.SelectionSHA256 == "" {
		proposal, err := input.ReadFile("selection.toml")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("input %s: missing selection.toml; stage inventory.toml, selection.toml, and saved sources (see providers/gzip/selection.toml)", options.Input)
			}
			return nil, err
		}
		options.SelectionSHA256 = digest(proposal)
	}
	inv, proposed, frozen, err := readScope(input.FS(), options.SelectionSHA256)
	if err != nil {
		return nil, err
	}
	if options.Jobs != "" && strings.TrimSpace(proposed.Request) != strings.TrimSpace(options.Jobs) {
		return nil, fmt.Errorf("selection.toml: request %q does not match --jobs %q", proposed.Request, options.Jobs)
	}
	requested, _, err := resolveTool(repo, strings.TrimSuffix(inv.Tool.Requested, " ("+identity.Executable+")"))
	if err != nil || requested.PublicName != identity.PublicName || inv.Tool.PublicName != identity.PublicName || inv.Tool.Executable != identity.Executable {
		return nil, fmt.Errorf("inventory.toml: tool conflicts with resolved graph identity")
	}
	// Capture validated bytes before creating any owned path. Copy only records and their pinned sources.
	files := map[string][]byte{}
	names := []string{"inventory.toml", "selection.toml"}
	for _, s := range inv.Sources {
		names = append(names, s.Location)
	}
	for _, name := range names {
		if name == "progress.toml" || name == "selection.sha256" {
			return nil, fmt.Errorf("inventory.toml: source path conflicts with a reserved record: %s", name)
		}
		data, err := fs.ReadFile(input.FS(), name)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	if digest(files["selection.toml"]) != options.SelectionSHA256 {
		return nil, fmt.Errorf("selection.toml changed during preflight")
	}
	sel, ds := records.DecodeSelection("selection.toml", files["selection.toml"])
	if len(ds) != 0 || digest(files["inventory.toml"]) != sel.InventorySHA256 {
		return nil, fmt.Errorf("inventory.toml changed during preflight")
	}
	for _, s := range inv.Sources {
		if digest(files[s.Location]) != s.SHA256 {
			return nil, fmt.Errorf("source %s changed during preflight", s.Location)
		}
	}
	if data, err := fs.ReadFile(input.FS(), "progress.toml"); err == nil {
		p, ds := records.DecodeProgress("progress.toml", data)
		if len(ds) != 0 {
			return nil, fmt.Errorf("progress.toml: invalid input: %v", ds)
		}
		if _, ds := frozen.Check(p, 0); len(ds) != 0 {
			return nil, fmt.Errorf("progress.toml: %v", ds)
		}
		files["progress.toml"] = data
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	r := AttemptRecord{
		Version: 1, ID: options.ID, Workspace: options.Workspace, Target: filepath.Join(options.Workspace, "target"),
		Tool: identity.PublicName, Requested: tool, Executable: identity.Executable, Mode: options.Mode, SelectionSHA256: options.SelectionSHA256,
	}
	if options.Grants != nil {
		r.Grants = *options.Grants
	}
	w, err := workspace.Create(parent, options.ID)
	if err != nil {
		return nil, err
	}
	// Failures retain their owned partial workspace for inspection; they never overwrite an existing attempt.
	dir := filepath.Join(w.Dir(), "records")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := writeNew(path, data); err != nil {
			return nil, err
		}
	}
	if err := writeNew(filepath.Join(dir, "selection.sha256"), []byte(options.SelectionSHA256+"\n")); err != nil {
		return nil, err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if err := writeNew(filepath.Join(w.Dir(), attemptFile), data); err != nil {
		return nil, err
	}
	return LoadAttempt(w.Dir(), tool)
}
