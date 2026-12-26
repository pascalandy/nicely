package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Target is the output of a command and its authorization.
type Target struct {
	Path          string
	Force, DryRun bool
}

// Written reports a file that a command wrote, or that its dry run plans.
type Written struct {
	Inputs    []string
	Output    string
	Format    string
	Pages     int
	Bytes     int64
	Overwrite bool
	// Repaired tells that mutool rebuilt a damaged input.
	Repaired bool
	// Printed is the text of a user script. Kind is the kind of an extracted resource.
	Printed, Kind string
	// KeyBits and AES are what MuPDF reads back from an encrypted file.
	KeyBits    int
	AES        bool
	encryption string
}

// job is one writing command, as write runs it.
type job struct {
	inputs []string
	// support holds files that the run reads and must not replace, such as a password file.
	support []string
	format  string
	// repairs accepts a damaged PDF. unplanned keeps a dry run from running the job.
	repairs, unplanned bool
	// need checks one input and returns its document.
	need func(session, string) (Document, error)
	// plan checks the request against the documents and returns the pages of the result.
	plan func(session, []Document) (int, error)
	// make writes the result at a private path. It can correct what the answer reports.
	make func(session, []Document, string, *Written) error
	// verify checks every byte of the result.
	verify func([]byte) error
}

// write shares preparation between a dry run and a run, then publishes one verified file.
func (c Client) write(ctx context.Context, call provider.Call, to Target, j job) (Written, error) {
	s, err := c.open(ctx, call)
	if err != nil {
		return Written{}, err
	}
	s.repairs = j.repairs
	for _, path := range append(append([]string{}, j.inputs...), j.support...) {
		if err := checkFile(path); err != nil {
			return Written{}, err
		}
		if err := platform.CheckDistinctPaths(path, to.Path); err != nil {
			return Written{}, &UsageError{"output", err.Error()}
		}
	}
	if strings.Contains(to.Path, "%") {
		return Written{}, &UsageError{"output", "mutool reads % in an output name as a page number"}
	}
	out := platform.FileOutput{Path: to.Path, Replace: to.Force}
	if err := out.Check(); err != nil {
		return Written{}, outputError(to.Path, err)
	}
	_, statErr := os.Lstat(to.Path)
	result := Written{Inputs: j.inputs, Output: to.Path, Format: j.format, Overwrite: statErr == nil}
	var docs []Document
	if j.need != nil {
		for _, path := range j.inputs {
			d, err := j.need(s, path)
			if err != nil {
				return Written{}, err
			}
			docs = append(docs, d)
			result.Repaired = result.Repaired || d.Repaired
		}
	}
	if result.Pages, err = j.plan(s, docs); err != nil {
		return Written{}, err
	}
	produce := func(stage string) error {
		if err := j.make(s, docs, stage, &result); err != nil {
			return err
		}
		if info, err := os.Stat(stage); err != nil || info.Size() == 0 {
			return &Error{CodeOutputInvalid, to.Path}
		}
		return nil
	}
	verify := func(r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		err = j.verify(data)
		var typed *Error
		if err != nil && !errors.As(err, &typed) {
			return &Error{CodeOutputInvalid, to.Path}
		}
		return err
	}
	switch {
	case !to.DryRun:
		result.Bytes, err = out.Publish(produce, verify)
	case !j.unplanned:
		err = rehearse(filepath.Ext(to.Path), produce, verify)
	}
	if err != nil {
		return Written{}, publishError(to.Path, err)
	}
	return result, nil
}

// rehearse makes and checks the same file in a private folder, so a dry run refuses what a run refuses.
func rehearse(extension string, produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-mupdftools-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "result"+extension)
	if err := produce(stage); err != nil {
		return err
	}
	file, err := os.Open(stage)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return verify(file)
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{CodeOutputConflict, path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{CodePermissionDenied, path}
	default:
		return &UsageError{"output", err.Error()}
	}
}

func publishError(path string, err error) error {
	var own *Error
	var outcome *OutcomeError
	var runtime *RuntimeError
	switch {
	case errors.As(err, &own), errors.As(err, &outcome), errors.As(err, &runtime):
		return err
	case errors.Is(err, fs.ErrExist), errors.Is(err, platform.ErrOutputChanged), errors.Is(err, fs.ErrPermission):
		return outputError(path, err)
	default:
		return &RuntimeError{err}
	}
}

// allPages plans a result with every page of every input.
func allPages(_ session, docs []Document) (int, error) {
	total := 0
	for _, d := range docs {
		total += d.Pages
	}
	return total, nil
}

// selected plans a result with the pages that the caller chose in one input.
func selected(pages string) func(session, []Document) (int, error) {
	return func(_ session, docs []Document) (int, error) { return countPages(pages, docs[0]) }
}

// reopen opens a PDF that mutool wrote and compares it with the plan.
// A repaired file was incomplete, and a wrong page count means that mutool dropped a part.
func (s session) reopen(stage string, want *Written) error {
	d, err := s.probe(stage)
	var outcome *OutcomeError
	if errors.As(err, &outcome) {
		return err
	}
	if err != nil || !d.PDF || d.Repaired || !d.Locked && d.Pages != want.Pages {
		return &Error{CodeOutputInvalid, want.Output}
	}
	return nil
}
