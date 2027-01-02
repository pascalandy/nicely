package client

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"golang.org/x/sys/unix"
)

// While the original is parked, cancellation must return control to rollback.
// Read bounded batches instead of collecting and sorting a whole directory.
func walkParked(ctx context.Context, path string, visit func(string) (bool, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := visit(path)
	if err != nil {
		return err
	}
	if !dir || ctx.Err() != nil {
		return ctx.Err()
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrOccupied
	}
	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := f.Readdirnames(64)
		if err == io.EOF {
			return ctx.Err()
		}
		if err != nil {
			return ErrOccupied
		}
		for _, name := range names {
			if err := walkParked(ctx, filepath.Join(path, name), visit); err != nil {
				return err
			}
		}
	}
}

func (p Plan) verifyParked(ctx context.Context, old string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	parentMount, err := mountID(filepath.Dir(old), true)
	if err != nil {
		return ErrOccupied
	}
	count := 0
	err = walkParked(ctx, old, func(path string) (bool, error) {
		rel, err := filepath.Rel(old, path)
		if err != nil {
			return false, ErrOccupied
		}
		was, ok := p.before[rel]
		if !ok {
			return false, ErrOccupied
		}
		current, err := mountID(path, true)
		if err != nil || current != parentMount {
			return false, ErrOccupied
		}
		now, err := os.Lstat(path)
		if err != nil {
			return false, ErrOccupied
		}
		if rel == "." {
			if !sameParkedRoot(was.info, now) {
				return false, ErrOccupied
			}
		} else if !platform.Unchanged(was.info, now) {
			return false, ErrOccupied
		}
		if now.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil || link != was.link {
				return false, ErrOccupied
			}
		}
		count++
		return now.IsDir(), nil
	})
	if err != nil {
		return err
	}
	if count != len(p.before) {
		return ErrOccupied
	}
	return nil
}
