package client

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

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
		if err := s.keepsComments(); err != nil {
			return nil, WriteResult{}, err
		}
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
		if err == nil && !res.Complete {
			err = &UnsupportedOutputError{Detail: "the edited file would lose a value"}
		}
		data = likeLines(data, s.contents[0])
		res.Changed = err == nil && !bytes.Equal(data, s.contents[0])
		return data, res, err
	})
}

// comments gives the marks that start a comment in each format.
var comments = map[string][]string{
	"yaml": {"#"}, "kyaml": {"#"}, "toml": {"#"}, "props": {"#", "!"}, "ini": {"#", ";"},
	"hcl": {"#", "//", "/*"}, "lua": {"--"}, "xml": {"<!--"},
}

// keepsComments writes the file unchanged through yq, and refuses the edit when a comment disappears.
// yq drops each comment of INI and Lua, and some of HCL and TOML (sources/yq-review-runs.txt).
func (s *session) keepsComments() error {
	count := func(text []byte) int {
		n := 0
		for _, mark := range comments[s.from] {
			n += bytes.Count(text, []byte(mark))
		}
		return n
	}
	before := count(s.contents[0])
	if before == 0 {
		return nil
	}
	same, err := s.run(".", s.req.Inputs, s.quoted()...)
	if err == nil && count(same) < before {
		err = &UnsupportedOutputError{Detail: "yq drops a comment of this file"}
	}
	return err
}

// likeLines ends each line of an edited text as the lines of the original end.
func likeLines(data, original []byte) []byte {
	if n := bytes.Count(original, []byte("\n")); n == 0 || bytes.Count(original, []byte("\r\n")) != n {
		return data
	}
	return bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}
