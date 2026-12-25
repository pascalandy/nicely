package client

import (
	"bytes"
	"os"
	"path/filepath"
)

// HCL has references such as var.name beside texts, and yq tells them apart only by the style of a node.
// A new text has no style, so yq writes it as a reference (sources/yq-review-runs.txt).
const (
	allTexts = `(.. | select(tag == "!!str"))`
	// markReferences keeps the references of the input in a variable, and marks each one with a style that HCL never gives.
	markReferences = `([.. | select(tag == "!!str" and style == "")] as $ncly_refs | ((.. | select(tag == "!!str" and style == "")) style = "single")`
	// writeTexts quotes each text. Only a mark whose value is still a reference of the input loses its quotes.
	writeTexts = `((.. | select(tag == "!!str" and style == "")) style = "double")` +
		` | with(.. | select(tag == "!!str" and style == "single" and (. as $v | [$ncly_refs[] | select(. == $v)] | length == 0)); . style = "double")` +
		` | ((.. | select(tag == "!!str" and style == "single")) style = ""))`
)

// written gives the expression of an output.
func (s *session) written() string {
	switch {
	case s.to != "hcl":
		return s.req.Expression
	case s.from != "hcl":
		return then(s.req.Expression, allTexts+` style="double"`)
	}
	return markReferences + " | " + then(s.req.Expression, writeTexts)
}

// keepsHCL writes each HCL input unchanged through yq, and refuses the file when a value or a reference differs.
// yq turns each reference of a list into a text, and damages a text of several lines.
func (s *session) keepsHCL() error {
	if s.from != "hcl" || s.to != "hcl" {
		return nil
	}
	list := func(path string) ([]byte, error) {
		return s.run(`[.. | select(kind == "scalar") | {"p": path, "t": tag, "s": style, "v": tostring}]`, []string{path}, "-p=hcl", "-o=json", "-I0")
	}
	copied := filepath.Join(s.dir, "same.hcl")
	for _, path := range s.req.Inputs {
		before, err := list(path)
		if err != nil {
			return err
		}
		same, err := s.run(".", []string{path}, "-p=hcl", "-o=hcl")
		if err != nil {
			return err
		}
		if err := os.WriteFile(copied, same, 0o600); err != nil {
			return &RuntimeError{Err: err}
		}
		if after, err := list(copied); err != nil || !bytes.Equal(before, after) {
			return &UnsupportedOutputError{Detail: "yq would change a reference or a long text of the HCL file " + filepath.Base(path)}
		}
	}
	return nil
}
