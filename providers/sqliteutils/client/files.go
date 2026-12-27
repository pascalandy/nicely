package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"golang.org/x/sys/unix"
)

// SQLite can keep committed pages outside the main file. Only accept a
// closed standalone database, including when publishing a new name.
func quiet(path string, exists bool) error {
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, fs.ErrNotExist) {
			return busy
		}
	}
	if !exists {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return database
	}
	defer func() { _ = f.Close() }()
	lock := unix.Flock_t{Type: unix.F_WRLCK, Whence: io.SeekStart}
	if unix.FcntlFlock(f.Fd(), unix.F_GETLK, &lock) != nil || lock.Type != unix.F_UNLCK {
		return busy
	}
	return nil
}

func stable(path string, was fs.FileInfo) error {
	now, err := os.Lstat(path)
	if was == nil && errors.Is(err, fs.ErrNotExist) {
		return quiet(path, false)
	}
	if was == nil && err == nil {
		return occupied
	}
	if was == nil || err != nil || !os.SameFile(was, now) || was.Size() != now.Size() || was.Mode() != now.Mode() || !was.ModTime().Equal(now.ModTime()) {
		return conflict
	}
	return quiet(path, true)
}

func header(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return database
	}
	defer func() { _ = f.Close() }()
	var b [100]byte
	if _, err = io.ReadFull(f, b[:]); err != nil || !bytes.Equal(b[:16], []byte("SQLite format 3\x00")) {
		return database
	}
	page := int64(binary.BigEndian.Uint16(b[16:]))
	if page == 1 {
		page = 65536
	}
	info, err := f.Stat()
	if err != nil || page < 512 || page&(page-1) != 0 || info.Size()%page != 0 || int64(binary.BigEndian.Uint32(b[28:]))*page != info.Size() {
		return database
	}
	return nil
}

func copyDB(from, to string) error {
	if err := header(from); err != nil {
		return err
	}
	src, err := os.Open(from)
	if err != nil {
		return database
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

func (s *session) process() error {
	path := s.call.Args[0]
	if !s.result.Write && s.job != "memory" {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return database
		}
		path = resolved
	}
	was, statErr := os.Lstat(path)
	memory := s.job == "memory"
	create := s.job == "save" || s.job == "create-database"
	dry := s.call.Flags["dry-run"] == "true"
	if err := s.check(); err != nil {
		return err
	}
	if !memory {
		if create {
			if was != nil {
				return occupied
			}
			if !errors.Is(statErr, fs.ErrNotExist) {
				return input
			}
		} else if statErr != nil || !was.Mode().IsRegular() || platform.CheckRegularInput(path) != nil {
			return database
		}
		if err := quiet(path, !create); err != nil {
			return err
		}
	}
	s.result.Replace = s.result.Write && !create
	if s.result.Replace && s.call.Flags["force"] != "true" {
		confirm := s.call
		if dry {
			confirm.Mode = contract.NonInteractive
		}
		ok, denied := provider.ConfirmOverwrite(s.ctx, confirm, path)
		if !ok {
			return &Failure{denied}
		}
	}
	out := platform.FileOutput{Path: path, Replace: s.result.Replace}
	if s.result.Write {
		if err := out.Check(); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return occupied
			}
			return input
		}
	}
	dir, err := os.MkdirTemp("", "sqlite-utils-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var digest [32]byte
	produce := func(stage string) error {
		var before [32]byte
		if !memory && !create {
			if err := copyDB(path, stage); err != nil {
				return err
			}
			if err := s.integrity(stage); err != nil {
				return err
			}
			before, _, err = fileHash(stage)
			if err != nil {
				return err
			}
		}
		if err := s.perform(stage, dir); err != nil {
			return err
		}
		if memory {
			return nil
		}
		// Only saved statistics intentionally mutate a disposable read snapshot.
		if !s.result.Write && s.job != "analyze-tables" {
			after, _, err := fileHash(stage)
			if err != nil || before != after || quiet(stage, true) != nil {
				return sqlError
			}
		}
		if s.result.Write {
			if err := header(stage); err != nil {
				return errMalformed
			}
			if err := s.integrity(stage); err != nil {
				var stop *Failure
				if errors.As(err, &stop) {
					return err
				}
				return errMalformed
			}
			if err := quiet(stage, true); err != nil {
				return err
			}
			digest, s.result.Size, err = fileHash(stage)
			if err != nil {
				return err
			}
			if !create && before != digest {
				s.result.Metrics["database_changed"] = 1
			} else if !create {
				s.result.Metrics["database_changed"] = 0
			}
		}
		return stable(path, was)
	}
	if !s.result.Write || dry {
		return produce(filepath.Join(dir, "work.db"))
	}
	_, err = out.Publish(produce, func(r io.Reader) error {
		hash := sha256.New()
		n, err := io.Copy(hash, r)
		if err != nil || n != s.result.Size || !bytes.Equal(hash.Sum(nil), digest[:]) {
			return errMalformed
		}
		return stable(path, was)
	})
	if errors.Is(err, fs.ErrExist) {
		return occupied
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return conflict
	}
	return err
}

func fileHash(path string) ([32]byte, int64, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, 0, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	copy(sum[:], h.Sum(nil))
	return sum, n, err
}
