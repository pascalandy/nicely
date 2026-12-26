package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
)

// batchTimeout ends rsync on a batch that stops early. Without it, rsync 3.5.2 waits forever.
// rsync is also silent while it rebuilds a large file, so the limit grows with the input.
func batchTimeout(batch string, old int64) (string, error) {
	const base, bytesPerSecond = 10, 20_000_000
	info, err := os.Stat(batch)
	if err != nil {
		return "", mapPath(batch, "input", err)
	}
	return "--timeout=" + strconv.FormatInt(base+(info.Size()+old)/bytesPerSecond, 10), nil
}

// rsync exits 0 after it discards a batch update, and only this line of --verbose says so.
// It comes on stdout for a batch of one file, and on stderr for a folder.
var discarded = regexp.MustCompile(`(?m)^WARNING: .* failed verification -- update discarded`)

// rsync drops --recursive on a batch of one file, and would then change that one file in the folder.
const fileBatch = "Clearing the --recurse (-r) option to match the batchfile."

// sameKind reports whether both paths are folders. It refuses a file beside a folder.
func sameKind(first, second string) (bool, error) {
	a, err := kindOf(first)
	if err != nil {
		return false, err
	}
	b, err := kindOf(second)
	if err != nil {
		return false, err
	}
	if a.IsDir() != b.IsDir() {
		return false, usage("compare", "one side is a file and the other is a folder")
	}
	return a.IsDir(), nil
}

// BatchCreate records how to turn old into updated, for two files or for two folders.
// It replays the batch on a private copy of old before it publishes the batch.
func (c Client) BatchCreate(ctx context.Context, call provider.Call, updated, old string, w Write) (Written, error) {
	if err := c.check(ctx, call); err != nil {
		return Written{}, err
	}
	folder, err := sameKind(updated, old)
	if err != nil {
		return Written{}, err
	}
	if folder {
		return c.createFolder(ctx, call, updated, old, w)
	}
	if err := checkContent(updated); err != nil {
		return Written{}, err
	}
	if err := checkFile(old); err != nil {
		return Written{}, err
	}
	basis, err := resolved(old)
	if err != nil {
		return Written{}, err
	}
	return publish(w, []string{updated, old}, func(stage string) error {
		ended, err := c.exec(ctx, call, updated, "--ignore-times", "--no-whole-file", "--copy-links",
			"--only-write-batch="+localArg(stage), "--", localArg(updated), localArg(basis))
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			return mapFailure(updated, ended)
		}
		replay := filepath.Join(filepath.Dir(stage), "replay")
		if err := replayed(c.applyFile(ctx, call, stage, old, replay)); err != nil {
			return err
		}
		return requireSame(replay, updated)
	})
}

// replayed hides the codes of a user batch from the caller of a new one.
func replayed(err error) error {
	var known *Error
	if errors.As(err, &known) {
		return drift("the new batch does not replay")
	}
	return err
}

func (c Client) createFolder(ctx context.Context, call provider.Call, updated, old string, w Write) (Written, error) {
	parent, name := parentOf(w.Output)
	real, err := absolute(parent)
	if err != nil {
		return Written{}, mapPath(w.Output, "output", err)
	}
	for _, input := range []string{updated, old} {
		folder, err := checkSource(input)
		if err != nil {
			return Written{}, err
		}
		if within(folder, filepath.Join(real, name)) {
			return Written{}, usage("overlap", "one folder holds the batch")
		}
	}
	var skipped int
	result, err := publish(w, nil, func(stage string) error {
		args := tree([]string{"--ignore-times", "--no-whole-file", "--delete", "--only-write-batch=" + localArg(stage)}, updated, old)
		ended, err := c.exec(ctx, call, updated, args...)
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			return mapFailure(updated, ended)
		}
		replay := filepath.Join(filepath.Dir(stage), "replay")
		if err := os.Mkdir(replay, 0o700); err != nil {
			return drift(err.Error())
		}
		defer removeTree(replay)
		if err := replayed(c.applyFolder(ctx, call, stage, old, replay)); err != nil {
			return err
		}
		rest, err := c.exec(ctx, call, updated, append([]string{"--dry-run"}, tree([]string{"--checksum", "--delete"}, updated, replay)...)...)
		if err != nil {
			return err
		}
		items, special, err := parseItems(rest.Stdout)
		if err != nil || rest.Exit != 0 || len(items) > 0 {
			return drift("the new batch does not replay")
		}
		skipped = special
		return nil
	})
	result.Folder, result.Skipped = true, skipped
	return result, err
}

// BatchApply rebuilds the updated file or folder from a batch and the old one, and changes neither.
func (c Client) BatchApply(ctx context.Context, call provider.Call, batch, old string, w Write) (Written, error) {
	if err := c.check(ctx, call); err != nil {
		return Written{}, err
	}
	if err := checkFile(batch); err != nil {
		return Written{}, err
	}
	info, err := kindOf(old)
	if err != nil {
		return Written{}, err
	}
	if !info.IsDir() {
		if err := checkFile(old); err != nil {
			return Written{}, err
		}
		result, err := publish(w, []string{batch, old}, func(stage string) error {
			return c.applyFile(ctx, call, batch, old, stage)
		})
		if err != nil || !w.DryRun {
			return result, err
		}
		real, err := resolved(old)
		if err != nil {
			return Written{}, err
		}
		return result, c.apply(ctx, call, batch, old, info.Size(), localArg(real), "--dry-run", "--ignore-times")
	}
	result := Written{Folder: true}
	if err := checkOutputFolder(w.Output, old); err != nil {
		return result, err
	}
	if w.DryRun {
		// rsync reads the whole batch against the old folder, and writes nothing.
		size, err := folderSize(old)
		if err != nil {
			return result, err
		}
		return result, c.apply(ctx, call, batch, old, size, folderArg(old), append(kept(), "--dry-run", "--ignore-times", "--delete")...)
	}
	err = publishFolder(w.Output, func(stage string) error {
		if err := c.applyFolder(ctx, call, batch, old, stage); err != nil {
			return err
		}
		result.Bytes, err = folderSize(stage)
		return err
	})
	return result, err
}

func (c Client) applyFile(ctx context.Context, call provider.Call, batch, old, target string) error {
	if err := copyFile(old, target); err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return drift(err.Error())
	}
	return c.apply(ctx, call, batch, old, info.Size(), localArg(target), "--ignore-times")
}

func (c Client) applyFolder(ctx context.Context, call provider.Call, batch, old, target string) error {
	ended, err := c.exec(ctx, call, old, tree(nil, old, target)...)
	if err != nil {
		return err
	}
	if ended.Exit != 0 {
		return mapFailure(old, ended)
	}
	size, err := folderSize(target)
	if err != nil {
		return err
	}
	return c.apply(ctx, call, batch, old, size, folderArg(target), append(kept(), "--ignore-times", "--delete")...)
}

func (c Client) apply(ctx context.Context, call provider.Call, batch, old string, size int64, target string, flags ...string) error {
	limit, err := batchTimeout(batch, size)
	if err != nil {
		return err
	}
	ended, err := c.exec(ctx, call, batch, append(flags, "--verbose", limit, "--read-batch="+localArg(batch), "--", target)...)
	switch {
	case err != nil:
		return err
	case bytes.Contains(ended.Stdout, []byte(fileBatch)):
		return coded(CodeInvalidBatch, batch)
	case discarded.Match(ended.Stdout) || discarded.Match(ended.Stderr):
		return coded(CodeBatchMismatch, old)
	case batchExits[ended.Exit]:
		return coded(CodeInvalidBatch, batch)
	case ended.Exit != 0:
		return mapFailure(batch, ended)
	}
	return nil
}

func copyFile(from, to string) (err error) {
	src, err := os.Open(from)
	if err != nil {
		return mapPath(from, "input", err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return drift(err.Error())
	}
	_, err = io.Copy(dst, src)
	if err = errors.Join(err, dst.Close()); err != nil {
		return drift(err.Error())
	}
	return nil
}
