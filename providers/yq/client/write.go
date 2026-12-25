package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// WriteResult reports a written file, or the plan of a dry run.
type WriteResult struct {
	Bytes int64
	Count int
	// Complete is false when the format lost a value of the results.
	Complete  bool
	Changed   bool
	Overwrite bool
}

// destination is one output path that the call may create, or replace when was is set.
type destination struct {
	path string
	was  fs.FileInfo
}

// reserve checks an output path before any work, in both modes.
func (r Request) reserve(path string) (destination, error) {
	err := platform.FileOutput{Path: path}.Check()
	switch {
	case err == nil:
		return destination{path: path}, nil
	case errors.Is(err, fs.ErrPermission):
		return destination{}, &PermissionDeniedError{Path: path}
	case !errors.Is(err, fs.ErrExist):
		return destination{}, &UsageError{Hint: "output", Detail: path}
	case !r.Force && !r.Allowed[path]:
		return destination{}, &OverwriteRequiredError{Path: path}
	}
	was, err := os.Lstat(path)
	if err != nil {
		return destination{}, &OutputConflictError{Path: path}
	}
	return destination{path: path, was: was}, nil
}

// unchanged reports whether a file to replace is still the one that the call checked.
func (d destination) unchanged() bool {
	if d.was == nil {
		return true
	}
	now, err := os.Lstat(d.path)
	return err == nil && os.SameFile(d.was, now) && d.was.Mode() == now.Mode() &&
		d.was.Size() == now.Size() && d.was.ModTime().Equal(now.ModTime())
}

// publish writes checked bytes to the path. The published copy must equal them.
func (d destination) publish(data []byte) error {
	_, err := platform.FileOutput{Path: d.path, Replace: d.was != nil}.Publish(
		func(stage string) error { return os.WriteFile(stage, data, 0o600) },
		func(r io.Reader) error {
			copied, err := io.ReadAll(r)
			switch {
			case err != nil:
				return err
			case !bytes.Equal(copied, data):
				return io.ErrUnexpectedEOF
			case !d.unchanged():
				return platform.ErrOutputChanged
			}
			return nil
		})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: d.path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: d.path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: d.path}
	}
	return &RuntimeError{Err: err}
}

// maker gives the checked bytes of one output.
type maker func(s *session) ([]byte, WriteResult, error)

// write shares every step of a run and its dry run, except the publication.
func (c Client) write(ctx context.Context, call provider.Call, req Request, to string, make maker) (WriteResult, error) {
	if err := c.check(ctx, call); err != nil {
		return WriteResult{}, err
	}
	for _, path := range req.Inputs {
		if platform.CheckDistinctPaths(path, req.Output) != nil {
			return WriteResult{}, &UsageError{Hint: "output", Detail: req.Output}
		}
	}
	dest, err := req.reserve(req.Output)
	if err != nil {
		return WriteResult{}, err
	}
	return c.finish(ctx, call, req, to, dest, make)
}

func (c Client) finish(ctx context.Context, call provider.Call, req Request, to string, dest destination, make maker) (WriteResult, error) {
	s, done, err := c.open(ctx, call, req, to)
	if err != nil {
		return WriteResult{}, err
	}
	defer done()
	data, res, err := make(s)
	if err != nil {
		return WriteResult{}, err
	}
	if len(data) == 0 {
		return WriteResult{}, &EmptyOutputError{}
	}
	res.Overwrite = dest.was != nil
	if req.DryRun {
		return res, nil
	}
	res.Bytes = int64(len(data))
	return res, dest.publish(data)
}

// document runs the expression once for its results and once for the output, then compares both.
func (s *session) document(produce func(expression string, flags []string) ([]byte, error)) ([]byte, WriteResult, error) {
	want, err := s.results()
	if err != nil {
		return nil, WriteResult{}, err
	}
	if err := admit(s.to, want); err != nil {
		return nil, WriteResult{}, err
	}
	expression := s.req.Expression
	if s.to == "hcl" && s.from != "hcl" {
		// Without quotes, HCL reads a string of another format as a reference.
		expression = then(expression, `(.. | select(tag == "!!str")) style="double"`)
	}
	data, err := produce(expression, s.quoted())
	if err != nil {
		return nil, WriteResult{}, err
	}
	complete, err := s.verify(data, want)
	return data, WriteResult{Count: len(want), Complete: complete}, err
}

// quoted gives the flags of an output that keeps the quotes of a lone text.
// Properties take no such flag, because yq then writes the quotes as a part of each value.
func (s *session) quoted() []string {
	flags := s.formats(s.to)
	if streams[s.to] {
		flags = append(flags, "-r=false")
	}
	return flags
}

func (s *session) print(expression string, flags []string) ([]byte, error) {
	return s.run(expression, s.req.Inputs, flags...)
}

// Transform writes the results for one file in the format of the output.
func (c Client) Transform(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	return c.convert(ctx, call, req, "eval")
}

// Combine loads every document of every file, then runs the expression once.
func (c Client) Combine(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	return c.convert(ctx, call, req, "eval-all")
}

// Build writes the results of an expression that reads no file.
func (c Client) Build(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	return c.convert(ctx, call, req, "eval")
}

func (c Client) convert(ctx context.Context, call provider.Call, req Request, verb string) (WriteResult, error) {
	to, targetErr := req.target(formatOf(req.Output))
	return c.write(ctx, call, req, to, func(s *session) ([]byte, WriteResult, error) {
		if targetErr != nil {
			return nil, WriteResult{}, targetErr
		}
		s.verb = verb
		return s.document(s.print)
	})
}

// Edit changes a file in place. yq edits a private copy, which then replaces the file.
func (c Client) Edit(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	if err := c.check(ctx, call); err != nil {
		return WriteResult{}, err
	}
	path := first(req.Inputs)
	if err := platform.CheckRegularInput(path); err != nil {
		return WriteResult{}, pathError(path, err)
	}
	dest, err := req.reserve(path)
	if err != nil {
		return WriteResult{}, err
	}
	from, err := req.source()
	if err != nil {
		return WriteResult{}, err
	}
	return c.finish(ctx, call, req, from, dest, func(s *session) ([]byte, WriteResult, error) {
		data, res, err := s.document(func(expression string, flags []string) ([]byte, error) {
			stage := filepath.Join(s.dir, "edit")
			if err := os.WriteFile(stage, s.contents[0], 0o600); err != nil {
				return nil, &RuntimeError{Err: err}
			}
			if _, err := s.run(expression, []string{stage}, append(flags, "-i")...); err != nil {
				return nil, err
			}
			data, err := os.ReadFile(stage)
			if err != nil {
				return nil, &RuntimeError{Err: err}
			}
			return data, nil
		})
		res.Changed = err == nil && !bytes.Equal(data, s.contents[0])
		return data, res, err
	})
}

// Text writes each result as plain text, without quotes.
func (c Client) Text(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	return c.write(ctx, call, req, "text", func(s *session) ([]byte, WriteResult, error) {
		want, err := s.results()
		if err != nil {
			return nil, WriteResult{}, err
		}
		end, flag := "\n", "-N"
		if req.NUL {
			end, flag = "\x00", "-0"
		}
		var text strings.Builder
		for _, node := range want {
			if node.Kind != yaml.ScalarNode {
				return nil, WriteResult{}, &UnsupportedOutputError{Detail: "a result is a map or a list, not a text"}
			}
			text.WriteString(node.Value + end)
		}
		data, err := s.run(then(s.req.Expression, "explode(.)"), req.Inputs, append(s.formats("yaml"), "-r", flag)...)
		if err == nil && string(data) != text.String() {
			err = drift("the text of yq differs from the results")
		}
		return data, WriteResult{Count: len(want), Complete: true}, err
	})
}

// FrontMatterTransform changes the front matter of a text file, and keeps every byte after it.
func (c Client) FrontMatterTransform(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	req.From = "yaml"
	return c.write(ctx, call, req, "yaml", func(s *session) ([]byte, WriteResult, error) {
		offset, err := frontMatter(req.Inputs[0], s.contents[0])
		if err != nil {
			return nil, WriteResult{}, err
		}
		want, err := s.results("--front-matter=extract")
		if err != nil {
			return nil, WriteResult{}, err
		}
		if len(want) != 1 || want[0].Kind != yaml.MappingNode {
			return nil, WriteResult{}, &UnsupportedOutputError{Detail: "a front matter holds one map"}
		}
		data, err := s.run(s.req.Expression, req.Inputs, append(s.formats("yaml"), "-r=false", "--front-matter=process")...)
		if err != nil {
			return nil, WriteResult{}, err
		}
		opening, _, _ := bytes.Cut(data, []byte("\n"))
		body := s.contents[0][offset:]
		if string(bytes.TrimSpace(opening)) != "---" {
			// yq drops this line when the result is a new map instead of the changed one.
			return nil, WriteResult{}, &ExpressionFailedError{Detail: "the result replaces the front matter instead of changing it"}
		}
		head, kept := bytes.CutSuffix(data, body)
		got, err := parseYAML(head)
		if !kept || err != nil || len(got) != 1 || !holds(want[0], got[0], false) {
			return nil, WriteResult{}, drift("yq gave a damaged front matter")
		}
		return data, WriteResult{Count: 1, Complete: true}, nil
	})
}
