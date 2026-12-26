package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Write names the destination of a new local file.
type Write struct {
	Output        string
	Force, DryRun bool
}

// Written reports a published file or its plan.
type Written struct {
	Bytes     int64
	Overwrite bool
	// Skipped counts the special files that a batch of a folder leaves out.
	Skipped int
	// Folder is true for a batch that rebuilds a folder.
	Folder bool
}

// publish runs produce on a private file, then publishes the exact bytes that produce approved.
func publish(w Write, inputs []string, produce func(stage string) error) (Written, error) {
	for _, input := range inputs {
		if err := platform.CheckDistinctPaths(input, w.Output); err != nil {
			return Written{}, usage("output", err.Error())
		}
	}
	out := platform.FileOutput{Path: w.Output, Replace: w.Force}
	if err := out.Check(); err != nil {
		return Written{}, mapOutput(w.Output, err)
	}
	_, statErr := os.Lstat(w.Output)
	result := Written{Overwrite: statErr == nil}
	if w.DryRun {
		return result, nil
	}
	var approved []byte
	size, err := out.Publish(func(stage string) error {
		err := produce(stage)
		if err == nil {
			approved, err = digest(stage)
		}
		return err
	}, func(r io.Reader) error {
		sum := sha256.New()
		if _, err := io.Copy(sum, r); err != nil {
			return err
		}
		if !bytes.Equal(sum.Sum(nil), approved) {
			return drift("the published bytes differ from the verified result")
		}
		return nil
	})
	if err != nil {
		return Written{}, mapPublish(w.Output, err)
	}
	result.Bytes = size
	return result, nil
}

func digest(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return nil, drift(err.Error())
	}
	return sum.Sum(nil), nil
}

func requireSame(result, source string) error {
	a, err := digest(result)
	if err != nil {
		return err
	}
	b, err := digest(source)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return drift("the result differs from the source")
	}
	return nil
}

// Copy writes the content of one file to a new or authorized path.
func (c Client) Copy(ctx context.Context, call provider.Call, source string, w Write) (Written, error) {
	if err := c.check(ctx, call); err != nil {
		return Written{}, err
	}
	if err := checkContent(source); err != nil {
		return Written{}, err
	}
	return publish(w, []string{source}, func(stage string) error {
		ended, err := c.exec(ctx, call, source, "--copy-links", "--", localArg(source), localArg(stage))
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			return mapFailure(source, ended)
		}
		return requireSame(stage, source)
	})
}
