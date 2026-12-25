package client

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// ExtractFile writes the current copy of one member to a file.
func (c Client) ExtractFile(ctx context.Context, call provider.Call, archive, name string, target Target) (Written, error) {
	if err := c.ready(ctx, call); err != nil {
		return Written{}, err
	}
	if err := checkArchive(archive); err != nil {
		return Written{}, err
	}
	if platform.CheckDistinctPaths(archive, target.Output) != nil {
		return Written{}, refuse(SamePath, target.Output)
	}
	out, result, err := target.open()
	if err != nil {
		return Written{}, err
	}
	members, err := readArchive(ctx, archive)
	if err != nil {
		return Written{}, err
	}
	var found member
	copies := 0
	for _, m := range members {
		if m.key() == strings.TrimRight(name, "/") {
			found = m
			copies++
		}
	}
	switch {
	case copies == 0:
		return Written{}, refuse(MemberNotFound, name)
	case !found.isFile():
		return Written{}, refuse(MemberNotFile, name)
	case found.size == 0:
		return Written{}, refuse(EmptyOutput, name)
	case target.DryRun:
		return result, nil
	}
	args := append([]string{"--extract", "--to-stdout", "--no-wildcards", "--occurrence=" + strconv.Itoa(copies)}, archiveFlag(archive)...)
	args = append(args, "--no-unquote", "--", found.name)
	result.BytesWritten, err = out.Publish(func(stage string) error {
		ended, problem, err := wrap.StreamFile(ctx, call, c.program(archive, args, nil), stage)
		switch {
		case problem != nil:
			return &WrapOutcomeError{*problem}
		case err != nil:
			return &RuntimeError{err}
		case ended.Exit != 0:
			return failure(archive, ended.Stderr)
		}
		return nil
	}, func(r io.Reader) error {
		sum, err := hash(contextReader{ctx, r})
		if err == nil && sum != found.sum {
			return broken("the content differs from the archive")
		}
		return err
	})
	return result, publishError(ctx, err, target.Output)
}
