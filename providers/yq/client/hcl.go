package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// written gives the expression of an output. Without quotes, HCL reads a text as a reference, such as var.name.
func (s *session) written() string {
	if s.to == "hcl" {
		return then(s.req.Expression, `(.. | select(tag == "!!str")) style="double"`)
	}
	return s.req.Expression
}

// parts lists each value and each map of a file with its style. Only the style tells a reference from a text,
// and a map such as m = {} from a block such as m {}.
const parts = `[.. | select(kind != "seq") | {"p": (path | map(tostring) | join("/")), "k": kind, "t": tag, "s": style, "v": ([select(kind == "scalar") | tostring] | join(""))}]`

type part struct{ P, K, T, S, V string }

func (s *session) parts(path string) ([]part, error) {
	raw, err := s.run(parts, []string{path}, "-p=hcl", "-o=json", "-I0")
	if err != nil {
		return nil, err
	}
	var found []part
	if err := json.Unmarshal(raw, &found); err != nil {
		return nil, drift("the list of values is not JSON")
	}
	return found, nil
}

// keepsMaps refuses an output where a map of an input became a block, because the two mean different things in HCL.
func (s *session) keepsMaps(path string) error {
	if s.from != "hcl" || s.to != "hcl" {
		return nil
	}
	written, err := s.parts(path)
	if err != nil {
		return err
	}
	for _, one := range written {
		if one.K == "map" && one.S == "" && s.maps[one.P] {
			return &UnsupportedOutputError{Detail: "yq would turn the HCL map " + one.P + " into a block"}
		}
	}
	return nil
}

// keepsHCL refuses a write from HCL to HCL when an input holds a reference, a call or another raw expression.
// yq mixes these up with texts when it changes or merges values (sources/yq-review-runs.txt).
// It also writes each other input unchanged through yq, because yq damages some texts of several lines and some nested maps.
func (s *session) keepsHCL() error {
	if s.from != "hcl" || s.to != "hcl" {
		return nil
	}
	s.maps = map[string]bool{}
	copied := filepath.Join(s.dir, "same.hcl")
	for _, path := range s.req.Inputs {
		before, err := s.parts(path)
		if err != nil {
			return err
		}
		for _, value := range before {
			if value.K == "map" && value.S != "" {
				s.maps[value.P] = true
			}
			if value.T == "!!str" && value.S == "" {
				return &UnsupportedOutputError{Detail: "yq cannot keep the HCL reference " + value.V}
			}
		}
		same, err := s.run(".", []string{path}, "-p=hcl", "-o=hcl")
		if err != nil {
			return err
		}
		if err := os.WriteFile(copied, same, 0o600); err != nil {
			return &RuntimeError{Err: err}
		}
		if after, err := s.parts(copied); err != nil || !slices.Equal(before, after) {
			return &UnsupportedOutputError{Detail: "yq would change a text or a map of the HCL file " + filepath.Base(path)}
		}
	}
	return nil
}
