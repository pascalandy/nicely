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
	if err := c.readyToWrite(ctx, call, target); err != nil {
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
	if target.DryRun {
		_, _, err := pick(ctx, archive, name)
		return result, err
	}
	var found member
	result.BytesWritten, err = out.Publish(func(stage string) error {
		// The archive is read here, so Publish notices another writer of the output from the start.
		var copies int
		if found, copies, err = pick(ctx, archive, name); err != nil {
			return err
		}
		args := append([]string{"--extract", "--to-stdout", "--no-wildcards", "--occurrence=" + strconv.Itoa(copies)}, archiveFlag(archive)...)
		args = append(args, "--no-unquote", "--", found.name)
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

// pick returns the current copy of a stored file, and how many copies the archive holds.
func pick(ctx context.Context, archive, name string) (found member, copies int, err error) {
	members, err := readArchive(ctx, archive, archive)
	if err != nil {
		return member{}, 0, err
	}
	for _, m := range members {
		if m.key() == strings.TrimRight(name, "/") {
			found = m
			copies++
		}
	}
	switch {
	case copies == 0:
		return member{}, 0, refuse(MemberNotFound, name)
	case !found.isFile():
		return member{}, 0, refuse(MemberNotFile, name)
	case found.size == 0:
		return member{}, 0, refuse(EmptyOutput, name)
	}
	return found, copies, nil
}
