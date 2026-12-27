package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Inspect both files before copying either. SQLite rebuilds its transient
// shared-memory index in the private directory. Never open the source in SQLite.
func inspect(path string) ([2]fs.FileInfo, *Failure) {
	var files [2]fs.FileInfo
	if _, err := os.Lstat(path + "-journal"); !errors.Is(err, fs.ErrNotExist) {
		return files, failure("IMSG_SIDECAR")
	}
	for i, suffix := range []string{"", "-wal"} {
		info, err := os.Lstat(path + suffix)
		if i == 1 && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return files, inputError(err)
		}
		if !info.Mode().IsRegular() || i == 1 && info.Size() > 0 && info.Size() < 32 {
			return files, failure("IMSG_SIDECAR")
		}
		files[i] = info
	}
	return files, nil
}

func unchanged(a, b fs.FileInfo) bool {
	if a == nil || b == nil {
		return a == b
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func copyFile(src, dst string, expected fs.FileInfo) (problem *Failure) {
	in, err := os.Open(src)
	if err != nil {
		return inputError(err)
	}
	defer func() {
		if err := in.Close(); err != nil && problem == nil {
			problem = failure(contract.Runtime)
		}
	}()
	if info, err := in.Stat(); err != nil || !unchanged(expected, info) {
		return failure("IMSG_SIDECAR")
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return failure(contract.Runtime)
	}
	_, err = io.CopyN(out, in, expected.Size())
	if closeErr := out.Close(); err != nil || closeErr != nil {
		return failure(contract.Runtime)
	}
	return nil
}

func (c Client) snapshot(ctx context.Context, call provider.Call, src, dir string) (string, *Failure) {
	dst := filepath.Join(dir, "chat.db")
	before, f := inspect(src)
	if f != nil {
		return "", f
	}
	for i, suffix := range []string{"", "-wal"} {
		if before[i] != nil {
			if f := copyFile(src+suffix, dst+suffix, before[i]); f != nil {
				return "", f
			}
		}
	}
	after, f := inspect(src)
	if f != nil || !unchanged(before[0], after[0]) || !unchanged(before[1], after[1]) {
		return "", failure("IMSG_SIDECAR")
	}
	// A closed WAL database can retain its WAL header without a sidecar.
	// imsg on macOS needs a self-contained rollback-mode snapshot.
	var header [20]byte
	file, err := os.Open(dst)
	if err != nil {
		return "", failure(contract.Runtime)
	}
	_, readErr := io.ReadFull(file, header[:])
	if err := file.Close(); err != nil {
		return "", failure(contract.Runtime)
	}
	walMode := readErr == nil && header[18] == 2 && header[19] == 2
	if before[1] != nil && before[1].Size() > 0 {
		if !walMode {
			return "", failure("IMSG_CORRUPT")
		}
		if f := validateWAL(dst+"-wal", before[1].Size(), header); f != nil {
			return "", f
		}
	}
	if walMode {
		// Apply committed frames before comparing logical and physical sizes.
		raw, f := c.run(ctx, call, "sqlite3", "-batch", "-safe", "-init", "/dev/null", dst, "pragma wal_checkpoint(truncate); pragma journal_mode=delete")
		if f != nil {
			return "", f
		}
		if string(raw) != "0|0|0\ndelete\n" {
			return "", failure("IMSG_SIDECAR")
		}
	}
	return dst, nil
}
