// Package client validates a safe subset of organize rules and runs the CLI.
package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"go.yaml.in/yaml/v3"
)

type (
	config struct{ Rules []rule }
	rule   struct {
		Name          string `yaml:"name,omitempty"`
		Locations     []string
		fileLocations map[string]bool
		Tags          []string            `yaml:"tags,omitempty"`
		Filters       []map[string]string `yaml:"filters,omitempty"`
		Actions       []map[string]string
	}
)

var literal = regexp.MustCompile(`^[a-zA-Z0-9_. -]+$`)

func safePath(s string) bool {
	if !filepath.IsLocal(s) {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if !literal.MatchString(part) || part == ".." || strings.TrimSpace(part) != part {
			return false
		}
	}
	return true
}

func (r rule) valid() bool {
	if len(r.Locations) == 0 || len(r.Actions) == 0 || (r.Name != "" && !literal.MatchString(r.Name)) {
		return false
	}
	for _, loc := range r.Locations {
		if !safePath(loc) {
			return false
		}
	}
	for _, tag := range r.Tags {
		if !literal.MatchString(tag) {
			return false
		}
	}
	for _, f := range r.Filters {
		if len(f) != 1 || !literal.MatchString(f["extension"]) {
			return false
		}
	}
	for i, a := range r.Actions {
		if len(a) != 1 {
			return false
		}
		for key, value := range a {
			if !safePath(value) || value == "." {
				return false
			}
			switch key {
			case "rename":
				if strings.Contains(value, "/") {
					return false
				}
			case "copy":
				if i != len(r.Actions)-1 {
					return false
				}
			case "move":
			default:
				return false
			}
		}
	}
	return true
}

func hasAnchorOrAlias(n *yaml.Node) bool {
	if n == nil {
		return false
	}
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return true
	}
	for _, child := range n.Content {
		if hasAnchorOrAlias(child) {
			return true
		}
	}
	return false
}

// Re-encode only validated fields. Never let a second parser reopen the
// caller's file or interpret YAML tags and aliases differently.
func readConfig(path string) ([]byte, config) {
	if platform.CheckRegularInput(path) != nil {
		return nil, config{}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, config{}
	}
	defer func() { _ = f.Close() }()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, config{}
	}
	nodeDec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if nodeDec.Decode(&doc) != nil || !errors.Is(nodeDec.Decode(new(yaml.Node)), io.EOF) || hasAnchorOrAlias(&doc) {
		return nil, config{}
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var c config
	if dec.Decode(&c) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) || len(c.Rules) == 0 {
		return nil, config{}
	}
	for _, r := range c.Rules {
		if !r.valid() {
			return nil, config{}
		}
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return nil, config{}
	}
	return data, c
}

// validateRulePaths rejects any symlink component inside the confirmed working root.
func validateRulePaths(cfg config, dir string) error {
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for i := range cfg.Rules {
		r := &cfg.Rules[i]
		r.fileLocations = make(map[string]bool)
		dirs := make([]string, 0, len(r.Locations)+1)
		for _, loc := range r.Locations {
			if err := noSymlinkPath(root, loc); err != nil {
				return err
			}
			// Remember explicit files before a move or rename removes them.
			clean := filepath.Clean(loc)
			if info, err := root.Lstat(clean); err == nil && info.Mode().IsRegular() {
				r.fileLocations[clean] = true
				clean = filepath.Dir(clean)
			}
			dirs = append(dirs, clean)
		}
		for _, a := range r.Actions {
			if dest, ok := a["move"]; ok {
				if err := noSymlinkPath(root, dest); err != nil {
					return err
				}
				clean := filepath.Clean(dest)
				if info, err := root.Lstat(clean); err == nil && info.IsDir() {
					dirs = append(dirs, clean)
				} else {
					dirs = append(dirs, filepath.Dir(clean))
				}
			}
			if dest, ok := a["copy"]; ok {
				if err := noSymlinkPath(root, dest); err != nil {
					return err
				}
			}
			if name, ok := a["rename"]; ok {
				for _, d := range dirs {
					if err := noSymlinkPath(root, filepath.Join(d, name)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func noSymlinkPath(root *os.Root, rel string) error {
	clean := filepath.Clean(rel)
	if clean == "." {
		return nil
	}
	prefix := ""
	for _, part := range strings.Split(filepath.ToSlash(clean), "/") {
		if prefix == "" {
			prefix = part
		} else {
			prefix += "/" + part
		}
		info, err := root.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fs.ErrPermission
		}
	}
	return nil
}
