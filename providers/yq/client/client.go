// Package client wraps yq behind typed requests, errors, and safe file publication.
package client

import (
	"context"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// runLimit stops an expression that never ends.
	runLimit = 10 * time.Minute
	// outputLimit bounds what one run of yq gives.
	outputLimit = 250_000_000
)

// Client runs yq through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// Request describes one call. Each command sets only the fields that it takes.
type Request struct {
	Expression string
	Inputs     []string
	Output     string
	// From and To name formats of yq. Without them, the extension of the path gives the format.
	From, To string
	Options  Options
	// NUL ends each text with a NUL character instead of a line break.
	NUL bool
	// Name is the expression that names each file of a split.
	Name   string
	DryRun bool
	Force  bool
	// Allowed holds the paths that a human agreed to replace.
	Allowed map[string]bool
	// front is true when only the front matter of the input is data.
	front bool
}

// session holds one checked call: its private folder, the content of its inputs, and its formats.
type session struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	req      Request
	verb     string
	dir      string
	from, to string
	options  []string
	contents [][]byte
	// maps holds the path of each map such as m = {} in the HCL inputs.
	maps map[string]bool
}

// check answers PREREQ_MISSING before any other work.
func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: "yq", Manifest: c.Manifest}); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// open reads every input and makes the private folder. The second result removes that folder.
// yq leaves temporary copies of an input in TMPDIR, so TMPDIR is this folder too.
func (c Client) open(ctx context.Context, call provider.Call, req Request, to string) (*session, func(), error) {
	if strings.TrimSpace(req.Expression) == "" {
		req.Expression = "."
	}
	s := &session{ctx: ctx, call: call, manifest: c.Manifest, req: req, verb: "eval", to: to}
	var err error
	if s.from, err = req.source(); err != nil {
		return nil, nil, err
	}
	if s.options, err = req.Options.args(s.from, to); err != nil {
		return nil, nil, err
	}
	for _, path := range req.Inputs {
		data, err := readInput(path, s.from)
		if err != nil {
			return nil, nil, err
		}
		if err := structured(path, data, req, s.from); err != nil {
			return nil, nil, err
		}
		s.contents = append(s.contents, data)
	}
	if s.from == "csv" || s.from == "tsv" {
		s.req.Expression = keepCodes + " | (" + req.Expression + "\n)"
	}
	if s.dir, err = os.MkdirTemp("", "ncly-yq-"); err != nil {
		return nil, nil, &RuntimeError{Err: err}
	}
	return s, func() { _ = os.RemoveAll(s.dir) }, nil
}

// yq runs one evaluation. The expression can reach neither the environment, nor another file, nor a program.
func (s *session) yq(expression string, inputs []string, flags ...string) (wrap.Ended, error) {
	args := []string{
		s.verb, "-M", "--security-disable-env-ops", "--security-disable-file-ops",
		"--yaml-fix-merge-anchor-to-spec",
	}
	args = append(append(args, flags...), "--expression="+expression)
	if len(inputs) == 0 {
		args = append(args, "-n")
	}
	args = append(args, "--")
	for _, path := range inputs {
		args = append(args, fileArg(path))
	}
	ended, problem := wrap.Exec(s.ctx, s.call, wrap.Program{
		Name: "yq", Args: args, Env: map[string]string{"TMPDIR": s.dir}, Timeout: runLimit,
		OutputLimit: outputLimit, Manifest: s.manifest, Input: first(inputs),
	})
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// run is yq for a call that must succeed.
func (s *session) run(expression string, inputs []string, flags ...string) ([]byte, error) {
	ended, err := s.yq(expression, inputs, flags...)
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, mapFailure(inputs, ended.Exit, ended.Stderr)
	}
	return ended.Stdout, nil
}

// keepCodes makes a text of each CSV value that yq would change as a number (sources/yq-review-runs.txt).
// Examples are the code 01234, 1e5, and a number with more than 15 characters.
const keepCodes = `with(.[][] | select((tag == "!!int" or tag == "!!float") and ` +
	`((tostring | test("^-?(0|[1-9][0-9]*)([.][0-9]+)?$") | not) or (tostring | length) > 15)); . tag = "!!str" | . style = "double")`

// formats gives the flags that select both formats. yq takes no input format without an input.
func (s *session) formats(to string) []string {
	flags := append([]string{"-o=" + to}, s.options...)
	if s.from != "" {
		flags = append(flags, "-p="+s.from)
	}
	return flags
}

// frames splits the output of -0, where a NUL character ends each result. A result without one was cut short.
func frames(stdout []byte) ([]string, error) {
	if len(stdout) == 0 {
		return nil, nil
	}
	text, whole := strings.CutSuffix(string(stdout), "\x00")
	if !whole {
		return nil, drift("the last result of yq has no end")
	}
	return strings.Split(text, "\x00"), nil
}

// then pipes a whole expression into an operator. The line break ends a comment.
func then(expression, operator string) string { return "(" + expression + "\n) | " + operator }

// results returns each result of the expression as a YAML node, which every other output is compared with.
// Except for a YAML output, each alias is replaced with its value.
func (s *session) results(flags ...string) ([]*yaml.Node, error) {
	expression := s.req.Expression
	if s.to != "yaml" {
		expression = then(expression, "explode(.)")
	}
	return s.nodes(expression, s.req.Inputs, append(s.formats("yaml"), flags...)...)
}

func (s *session) nodes(expression string, inputs []string, flags ...string) ([]*yaml.Node, error) {
	stdout, err := s.run(expression, inputs, append(flags, "-0", "-r=false")...)
	if err != nil {
		return nil, err
	}
	texts, err := frames(stdout)
	if err != nil {
		return nil, err
	}
	nodes := make([]*yaml.Node, 0, len(texts))
	for _, text := range texts {
		// -0 drops the last line break, which belongs to the value of a block text.
		found, err := parseYAML([]byte(text + "\n"))
		if err != nil || len(found) > 1 {
			return nil, drift("a result of yq is not one YAML document")
		}
		if len(found) == 0 {
			found = []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!null"}}
		}
		nodes = append(nodes, found[0])
	}
	return nodes, nil
}
