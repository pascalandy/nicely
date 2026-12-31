// Package client validates a safe subset of organize rules and runs the CLI.
package client

import (
	"bytes"
	"errors"
	"io"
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
		Name      string `yaml:"name,omitempty"`
		Locations []string
		Tags      []string            `yaml:"tags,omitempty"`
		Filters   []map[string]string `yaml:"filters,omitempty"`
		Actions   []map[string]string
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
func readConfig(path string) ([]byte, int) {
	if platform.CheckRegularInput(path) != nil {
		return nil, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0
	}
	defer func() { _ = f.Close() }()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, 0
	}
	nodeDec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if nodeDec.Decode(&doc) != nil || !errors.Is(nodeDec.Decode(new(yaml.Node)), io.EOF) || hasAnchorOrAlias(&doc) {
		return nil, 0
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var c config
	if dec.Decode(&c) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) || len(c.Rules) == 0 {
		return nil, 0
	}
	for _, r := range c.Rules {
		if !r.valid() {
			return nil, 0
		}
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return nil, 0
	}
	return data, len(c.Rules)
}
