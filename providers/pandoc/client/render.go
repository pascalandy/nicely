package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func (j Job) render(ctx context.Context, c provider.Call, dir string) ([]byte, *contract.Outcome) {
	p := j.program
	bad := func() ([]byte, *contract.Outcome) { _, o := invalid(c); return nil, o }
	run := func(args ...string) ([]byte, *contract.Outcome) {
		p.Args = args
		end, o := wrap.Exec(ctx, c, p)
		if o != nil {
			return nil, o
		}
		if strings.Contains(string(end.Stderr), "is not UTF-8 encoded: falling back to latin1.") {
			return bad()
		}
		if end.Exit != 0 {
			switch end.Exit {
			case 23, 44, 63, 64, 93:
				return bad()
			}
			for _, pattern := range inputErrors {
				if strings.Contains(string(end.Stderr), pattern) {
					return bad()
				}
			}
			failure := end.Failed()
			return nil, &failure
		}
		return end.Stdout, nil
	}
	if j.op == "reference" {
		return run("--print-default-data-file=" + j.input)
	}
	path := platform.FileArg(j.input)
	if !filepath.IsAbs(path) {
		path = "./" + path
	}
	if j.op == "extract" {
		p.Args = []string{"--sandbox", "--from=" + j.from, "", "--", path}
		if err := mediaWriter(&p, dir); err != nil {
			out := provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
			return nil, &out
		}
		raw, o := run(p.Args...)
		if o != nil {
			return nil, o
		}
		archive, ok := bundle(raw)
		if !ok {
			return bad()
		}
		return archive, nil
	}
	args := []string{"--sandbox", "--from=" + j.from, "--to=" + j.to}
	if c.Flags["standalone"] == "true" {
		args = append(args, "--standalone")
	}
	switch base(j.to) {
	case "docx", "odt", "pptx", "epub", "epub2", "epub3", "chunkedhtml", "pdf":
		ast, o := run("--sandbox", "--from="+j.from, "--to=json", "--", path)
		if o != nil {
			return nil, o
		}
		if !safeDocument(ast) {
			return bad()
		}
		path = dir + "document.json"
		if err := os.WriteFile(path, ast, 0o600); err != nil {
			out := provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
			return nil, &out
		}
		if !filepath.IsAbs(path) {
			path = "./" + path
		}
		args = []string{"--from=json", "--to=" + j.to, "--output=-"}
		if j.op == "pdf" {
			args = append(args, "--sandbox", "--pdf-engine=typst")
		}
	}
	return run(append(args, "--", path)...)
}

// Only Pandoc's sandbox sees the source. Reject resource nodes, raw markup,
// executable metadata and custom attributes before invoking a native writer.
func safeDocument(data []byte) bool {
	var doc struct {
		Blocks  []any
		Meta    map[string]any
		Version []int `json:"pandoc-api-version"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.Version) == 0 || doc.Blocks == nil || doc.Meta == nil {
		return false
	}
	for k, v := range doc.Meta {
		switch k {
		case "title", "author", "date", "subtitle", "abstract", "keywords":
			if !safeNode(v) {
				return false
			}
		default:
			return false
		}
	}
	return safeNode(doc.Blocks)
}

func safeNode(v any) bool {
	switch x := v.(type) {
	case []any:
		for _, child := range x {
			if !safeNode(child) {
				return false
			}
		}
	case map[string]any:
		switch x["t"] {
		case "Plain", "Para", "LineBlock", "Str", "Space", "SoftBreak", "LineBreak", "Emph", "Strong", "Underline", "Strikeout", "SmallCaps", "Superscript", "Subscript", "BlockQuote", "BulletList", "OrderedList", "DefinitionList", "HorizontalRule", "Note", "Quoted", "SingleQuote", "DoubleQuote", "DefaultStyle", "DefaultDelim", "Decimal", "Period", "MetaInlines", "MetaString", "MetaBlocks", "MetaList":
		case "Header", "CodeBlock", "Code", "Div", "Span":
			parts, ok := x["c"].([]any)
			if !ok || len(parts) < 2 {
				return false
			}
			i := 0
			if x["t"] == "Header" {
				i = 1
			}
			attr, ok := parts[i].([]any)
			if !ok || len(attr) != 3 {
				return false
			}
			kv, ok := attr[2].([]any)
			if !ok || len(kv) != 0 {
				return false
			}
		default:
			return false
		}
		return safeNode(x["c"])
	}
	return true
}
