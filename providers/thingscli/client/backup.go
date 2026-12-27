package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Opening even a read-only WAL connection can change the shared-memory index.
// Stage only durable files, then let SQLite rebuild the index in private.
func stage(ctx context.Context, src, dst string) error {
	for range 3 {
		if err := ctx.Err(); err != nil {
			return err
		}
		first, err := capture(src, dst)
		if err != nil {
			return err
		}
		second, err := capture(src, "")
		if err == nil && first == second {
			return nil
		}
	}
	return fs.ErrInvalid
}

type image struct {
	main, wal [sha256.Size]byte
}

func capture(src, dst string) (image, error) {
	var img image
	if info, err := os.Stat(src + "-journal"); err == nil && info.Size() > 0 || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return img, fs.ErrInvalid
	}
	for _, part := range []struct {
		suffix string
		sum    *[sha256.Size]byte
	}{{"", &img.main}, {"-wal", &img.wal}} {
		path := src + part.suffix
		err := platform.CheckRegularInput(path)
		if part.suffix != "" && errors.Is(err, fs.ErrNotExist) {
			if dst != "" {
				if err := os.Remove(dst + part.suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return img, err
				}
			}
			continue
		}
		if err != nil {
			return img, err
		}
		if err = copyPart(path, dst, part.suffix, part.sum); err != nil {
			return img, err
		}
	}
	return img, nil
}

func copyPart(path, dst, suffix string, sum *[sha256.Size]byte) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	hash := sha256.New()
	var out io.Writer = hash
	var file *os.File
	if dst != "" {
		file, err = os.OpenFile(dst+suffix, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		out = io.MultiWriter(file, hash)
	}
	_, err = io.Copy(out, in)
	if file != nil {
		err = errors.Join(err, file.Close())
	}
	copy(sum[:], hash.Sum(nil))
	return err
}

func backup(ctx context.Context, c provider.Call, sql wrap.Program, dir string) (string, *contract.Outcome) {
	src, err := filepath.EvalSymlinks(c.Args[0])
	if err != nil {
		return "", fail(c, "THINGSCLI_READ", "read")
	}
	staged := filepath.Join(dir, "source.sqlite")
	if stage(ctx, src, staged) != nil {
		return "", fail(c, "THINGSCLI_WAL", "wal")
	}
	var j journal
	if !j.valid(staged, src) {
		return "", fail(c, "THINGSCLI_WAL_INVALID", "wal_invalid")
	}
	if problem := snapshot(c, staged, &j); problem != nil {
		return "", problem
	}
	path := filepath.Join(dir, "copy.sqlite")
	sql.Args = []string{"-batch", "-readonly", "-init", "/dev/null", platform.FileArg(staged), ".backup " + strconv.Quote(path)}
	r, problem := wrap.Exec(ctx, c, sql)
	if problem != nil {
		return "", problem
	}
	if r.Exit != 0 {
		return "", failure(c, r)
	}
	if problem = snapshot(c, path, &journal{}); problem != nil {
		return "", problem
	}
	return path, integrity(ctx, c, sql, path)
}

// sources/probes.txt records each diagnostic from sqlite3 and things.py.
var diagnostics = []struct {
	pattern string
	code    contract.Code
	key     string
}{
	{"malformed database schema", "THINGSCLI_INVALID", "invalid"},
	{"database disk image is malformed", "THINGSCLI_INVALID", "invalid"},
	{"ValueError: Unrecognized tag type:", "THINGSCLI_TAG", "tag"},
}

func failure(c provider.Call, r wrap.Ended) *contract.Outcome {
	for _, d := range diagnostics {
		if bytes.Contains(r.Stderr, []byte(d.pattern)) {
			return fail(c, d.code, d.key)
		}
	}
	o := r.Failed()
	return &o
}
