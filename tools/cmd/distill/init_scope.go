package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

func formatDiagnostics(label string, ds []records.Diagnostic) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d issues):\n", label, len(ds))
	for _, d := range ds {
		loc := d.File
		if d.Field != "" {
			loc += " " + d.Field
		}
		if d.Job != "" {
			loc += " [" + d.Job + "]"
		}
		fmt.Fprintf(&b, "  - %s: %s\n", loc, d.Message)
	}
	b.WriteString("hint: see docs/north-star/contract/distillation-records.md and providers/gzip/inventory.toml for valid record examples")
	return errors.New(b.String())
}

func readScope(files fs.FS, pin string) (inventory.Inventory, records.Selection, *selection.Frozen, error) {
	frozen, ds := selection.Freeze(files, pin)
	if len(ds) != 0 {
		return inventory.Inventory{}, records.Selection{}, nil, formatDiagnostics("scope", ds)
	}
	data, err := fs.ReadFile(files, "selection.toml")
	if err != nil {
		return inventory.Inventory{}, records.Selection{}, nil, err
	}
	sel, ds := records.DecodeSelection("selection.toml", data)
	if len(ds) != 0 || digest(data) != pin {
		return inventory.Inventory{}, records.Selection{}, nil, fmt.Errorf("selection changed while reading scope")
	}
	data, err = fs.ReadFile(files, "inventory.toml")
	if err != nil {
		return inventory.Inventory{}, records.Selection{}, nil, err
	}
	inv, ds := inventory.Decode("inventory.toml", data)
	if len(ds) != 0 || digest(data) != sel.InventorySHA256 {
		return inventory.Inventory{}, records.Selection{}, nil, fmt.Errorf("inventory changed while reading scope")
	}
	return inv, sel, frozen, nil
}

func toolAliases(name string) []string {
	switch name {
	case "imagemagick":
		return []string{"ImageMagick", "magick"}
	case "ripgrep":
		return []string{"rg"}
	case "rg":
		return []string{"ripgrep"}
	}
	return nil
}

func resolveTool(repo, request string) (inventory.Identity, bool, error) {
	var graph struct {
		Tool map[string]struct {
			Kind, Provider, Executable string
			Aliases                    []string
		}
	}
	if _, err := toml.DecodeFile(filepath.Join(repo, "docs", "tool-graph", "graph.toml"), &graph); err != nil {
		return inventory.Identity{}, false, err
	}
	var catalog []inventory.Identity
	registeredNames := make(map[string]bool)
	for name, t := range graph.Tool {
		if t.Kind != "cli" {
			continue
		}
		exe := t.Executable
		if exe == "" {
			exe = name
		}
		switch name {
		case "imagemagick":
			exe = "magick"
		case "ripgrep-all":
			exe = "rga"
		case "ripgrep":
			exe = "rg"
		case "ghostscript":
			exe = "gs"
		case "libheif":
			exe = "heif-dec"
		case "librsvg":
			exe = "rsvg-convert"
		case "zbar":
			exe = "zbarimg"
		}
		public := name
		if t.Provider != "" {
			public = t.Provider
			registeredNames[public] = true
		}
		aliases := append(t.Aliases, name)
		catalog = append(catalog, inventory.Identity{PublicName: public, Executable: exe, Aliases: append(aliases, toolAliases(name)...)})
	}
	// The qualification's ripgrep candidate is distinct from the graph's ripgrep-all entry.
	_, hasRG := graph.Tool["rg"]
	if _, ok := graph.Tool["ripgrep"]; !ok && !hasRG {
		catalog = append(catalog, inventory.Identity{PublicName: "rg", Executable: "rg", Aliases: []string{"ripgrep"}})
	}
	identity, ds := inventory.Resolve(request, catalog)
	if len(ds) != 0 {
		return identity, false, formatDiagnostics("tool", ds)
	}
	registered := registeredNames[identity.PublicName]
	entries, err := os.ReadDir(filepath.Join(repo, "providers"))
	if err != nil {
		return identity, false, err
	}
	for _, entry := range entries {
		var manifest struct{ Commands []struct{ Path string } }
		path := filepath.Join(repo, "providers", entry.Name(), "manifest.toml")
		if _, err := toml.DecodeFile(path, &manifest); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return identity, false, err
		}
		for _, command := range manifest.Commands {
			if words := strings.Fields(command.Path); len(words) > 0 && words[0] == identity.PublicName {
				registered = true
			}
		}
	}
	return identity, registered, nil
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func readJSONFile(path string, dst any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: expected a regular record", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: expected exactly one JSON object", path)
	}
	return nil
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}
