package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/sdk/provider"
)

// CheckResult reports whether at least one result of an expression is neither false nor null.
type CheckResult struct {
	Passed bool
	Count  int
}

// jsonValues returns each result as JSON, with its numbers unchanged.
func jsonValues(stdout []byte) ([]json.RawMessage, error) {
	texts, err := frames(stdout)
	if err != nil {
		return nil, err
	}
	values := make([]json.RawMessage, 0, len(texts))
	for _, text := range texts {
		if !json.Valid([]byte(text)) {
			return nil, drift("a result of yq is not JSON")
		}
		values = append(values, json.RawMessage(text))
	}
	return values, nil
}

// Query returns each result of the expression for one or more files.
func (c Client) Query(ctx context.Context, call provider.Call, req Request) ([]json.RawMessage, error) {
	return c.values(ctx, call, req)
}

// FrontMatterQuery returns each result of the expression for the front matter of a text file.
func (c Client) FrontMatterQuery(ctx context.Context, call provider.Call, req Request) ([]json.RawMessage, error) {
	req.From, req.front = "yaml", true
	return c.values(ctx, call, req, "--front-matter=extract")
}

func (c Client) values(ctx context.Context, call provider.Call, req Request, flags ...string) ([]json.RawMessage, error) {
	if err := c.check(ctx, call); err != nil {
		return nil, err
	}
	s, done, err := c.open(ctx, call, req, "json")
	if err != nil {
		return nil, err
	}
	defer done()
	if len(flags) > 0 {
		if _, err := frontMatter(req.Inputs[0], s.contents[0]); err != nil {
			return nil, err
		}
	}
	stdout, err := s.run(s.req.Expression, req.Inputs, append(append(s.formats("json"), "-0", "-I0"), flags...)...)
	if err != nil {
		return nil, err
	}
	return jsonValues(stdout)
}

// Check runs the expression with -e. The exit of yq must agree with its results.
func (c Client) Check(ctx context.Context, call provider.Call, req Request) (CheckResult, error) {
	if err := c.check(ctx, call); err != nil {
		return CheckResult{}, err
	}
	s, done, err := c.open(ctx, call, req, "json")
	if err != nil {
		return CheckResult{}, err
	}
	defer done()
	ended, err := s.yq(s.req.Expression, req.Inputs, append(s.formats("json"), "-0", "-I0", "-e")...)
	if err != nil {
		return CheckResult{}, err
	}
	if ended.Exit != 0 {
		var none *NoMatchError
		if err := mapFailure(req.Inputs, ended.Exit, ended.Stderr); !errors.As(err, &none) {
			return CheckResult{}, err
		}
	}
	values, err := jsonValues(ended.Stdout)
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{Count: len(values)}
	for _, value := range values {
		res.Passed = res.Passed || string(value) != "false" && string(value) != "null"
	}
	if res.Passed != (ended.Exit == 0) {
		return CheckResult{}, drift("the exit and the results of yq differ")
	}
	return res, nil
}

// Node is one node of a document, as --debug-node-info describes it.
type Node struct {
	Kind        string `yaml:"kind" json:"kind"`
	Tag         string `yaml:"tag" json:"tag,omitempty"`
	Value       string `yaml:"value" json:"value"`
	Style       string `yaml:"style" json:"style,omitempty"`
	Anchor      string `yaml:"anchor" json:"anchor,omitempty"`
	HeadComment string `yaml:"headComment" json:"head_comment,omitempty"`
	LineComment string `yaml:"lineComment" json:"line_comment,omitempty"`
	FootComment string `yaml:"footComment" json:"foot_comment,omitempty"`
	Line        int    `yaml:"line" json:"line"`
	Column      int    `yaml:"column" json:"column"`
	Content     []Node `yaml:"content" json:"content,omitempty"`
}

// Size counts the node and every node inside it.
func (n Node) Size() int {
	size := 1
	for _, child := range n.Content {
		size += child.Size()
	}
	return size
}

// Inspect describes the node of each result, with its place in the file.
func (c Client) Inspect(ctx context.Context, call provider.Call, req Request) ([]Node, error) {
	if err := c.check(ctx, call); err != nil {
		return nil, err
	}
	s, done, err := c.open(ctx, call, req, "yaml")
	if err != nil {
		return nil, err
	}
	defer done()
	stdout, err := s.run(s.req.Expression, req.Inputs, append(s.formats("yaml"), "--debug-node-info")...)
	if err != nil {
		return nil, err
	}
	return parseNodes(stdout)
}

// parseNodes reads the reports of --debug-node-info. An empty line ends each one, and its first key is kind.
func parseNodes(stdout []byte) ([]Node, error) {
	nodes := []Node{}
	if len(bytes.TrimSpace(stdout)) == 0 {
		return nodes, nil
	}
	if !bytes.HasPrefix(stdout, []byte("kind: ")) || !bytes.HasSuffix(stdout, []byte("\n\n")) {
		return nil, drift("unexpected node report")
	}
	for _, report := range strings.Split("\n"+string(stdout), "\nkind: ")[1:] {
		dec := yaml.NewDecoder(strings.NewReader("kind: " + report))
		dec.KnownFields(true)
		var node Node
		if err := dec.Decode(&node); err != nil {
			return nil, drift("unexpected node report: %w", err)
		}
		if node.Kind == "" {
			return nil, drift("a node report without a kind")
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// Line returns a JSON value as one safe line of human text.
func Line(v json.RawMessage) string {
	var b strings.Builder
	for _, c := range string(v) {
		if strconv.IsGraphic(c) {
			b.WriteRune(c)
			continue
		}
		quoted, err := json.Marshal(string(c))
		if text := strings.Trim(string(quoted), `"`); err == nil && strings.HasPrefix(text, `\u`) {
			b.WriteString(text)
			continue
		}
		b.WriteString(strings.Trim(strconv.QuoteToASCII(string(c)), `"`))
	}
	return b.String()
}
