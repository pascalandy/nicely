package client

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// written gives the expression of an output. Without quotes, HCL reads a text as a reference, such as var.name.
func (s *session) written() string {
	if s.to == "hcl" {
		return then(s.req.Expression, `(.. | select(tag == "!!str")) style="double"`)
	}
	return s.req.Expression
}

// scalars lists each value of a file with its style. Only the style tells a reference from a text.
const scalars = `[.. | select(kind == "scalar") | {"p": (path | map(tostring) | join("/")), "t": tag, "s": style, "v": tostring}]`

// keepsHCL refuses a write from HCL to HCL when an input holds a reference, a call or another raw expression.
// yq mixes these up with texts when it changes or merges values (sources/yq-review-runs.txt).
// It also writes each other input unchanged through yq, because yq damages some texts of several lines.
func (s *session) keepsHCL() error {
	if s.from != "hcl" || s.to != "hcl" {
		return nil
	}
	list := func(path string) ([]byte, error) { return s.run(scalars, []string{path}, "-p=hcl", "-o=json", "-I0") }
	copied := filepath.Join(s.dir, "same.hcl")
	for _, path := range s.req.Inputs {
		before, err := list(path)
		if err != nil {
			return err
		}
		var values []struct{ T, S, V string }
		if err := json.Unmarshal(before, &values); err != nil {
			return drift("the list of values is not JSON")
		}
		for _, value := range values {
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
		if after, err := list(copied); err != nil || !bytes.Equal(before, after) {
			return &UnsupportedOutputError{Detail: "yq would change a text of the HCL file " + filepath.Base(path)}
		}
	}
	return nil
}
