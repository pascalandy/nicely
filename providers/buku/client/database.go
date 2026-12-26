package client

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	// lockWait is how long a write waits for another write of Nicely on the same database.
	lockWait = 30 * time.Second
	// fileLimit bounds a database or an input, which the client keeps in memory.
	fileLimit = 256_000_000
)

// parts are the files that can hold a part of one SQLite database.
var parts = []string{"", "-journal", "-wal"}

// table finds the schema of buku. Without this check, buku adds its table to the database of another program.
var table = regexp.MustCompile("(?i)CREATE TABLE [\"'`\\[]?bookmarks\\b")

// database is the file that a call works on.
type database struct {
	path    string
	missing bool
	stamp   string
}

// locate finds the file that buku itself would use, unless the caller names one.
func locate(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	dir := os.Getenv("BUKU_DEFAULT_DBDIR")
	if data := os.Getenv("XDG_DATA_HOME"); dir == "" && data != "" {
		dir = filepath.Join(data, "buku")
	}
	if home := os.Getenv("HOME"); dir == "" && home != "" {
		dir = filepath.Join(home, ".local", "share", "buku")
	}
	if dir == "" {
		return "", &InvalidError{Hint: "database", Detail: "HOME"}
	}
	return filepath.Join(dir, "bookmarks.db"), nil
}

// open checks the database before any run. The flag create lets a write start a new one.
func open(given string, create, write bool) (database, error) {
	path, err := locate(given)
	if err != nil {
		return database{}, err
	}
	// Without its folder, a path such as none/../b.db leads nowhere. The names below would drop none/.. from it.
	if info, err := os.Stat(trimmed(path)); given != "" {
		switch {
		case errors.Is(err, fs.ErrNotExist) && !create:
			return database{}, &CodeError{Code: CodeDatabaseNotFound, Detail: path}
		case errors.Is(err, fs.ErrPermission):
			return database{}, &CodeError{Code: CodePermissionDenied, Detail: path}
		case err != nil || !info.IsDir():
			return database{}, &InvalidError{Hint: "database", Detail: path}
		}
	}
	// buku removes ".." from a path before it follows a link, so it gets the real path.
	d := database{path: path}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		d.path = real
	} else if dir, err := filepath.EvalSymlinks(trimmed(path)); err == nil {
		d.path = filepath.Join(dir, filepath.Base(path))
	}
	if d.path, err = filepath.Abs(d.path); err != nil {
		return d, err
	}
	if _, err := os.Lstat(d.path + ".enc"); err == nil {
		return d, &CodeError{Code: CodeDatabaseEncrypted, Detail: path}
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !create:
		return d, &CodeError{Code: CodeDatabaseNotFound, Detail: path}
	case errors.Is(err, fs.ErrNotExist):
		_, link := os.Lstat(path)
		parent, err := os.Stat(trimmed(path))
		if link == nil || given != "" && (err != nil || !parent.IsDir()) {
			return d, &InvalidError{Hint: "database", Detail: path}
		}
		d.missing = true
	case errors.Is(err, fs.ErrPermission):
		return d, &CodeError{Code: CodePermissionDenied, Detail: path}
	case err != nil || !info.Mode().IsRegular() || info.Size() > fileLimit:
		return d, &InvalidError{Hint: "database", Detail: path}
	default:
		mode := os.O_RDONLY
		if write {
			mode = os.O_RDWR
		}
		f, err := os.OpenFile(path, mode, 0)
		if err != nil {
			return d, &CodeError{Code: CodePermissionDenied, Detail: path}
		}
		_ = f.Close()
	}
	d.stamp = stamp(d.path)
	return d, nil
}

// trimmed gives the folder of a path without a change of its "..".
func trimmed(path string) string {
	dir, _ := filepath.Split(path)
	if dir == "" {
		return "."
	}
	if len(dir) > 1 {
		dir = dir[:len(dir)-1]
	}
	return dir
}

// stamp changes with each write to the database.
func stamp(path string) string {
	text := ""
	for _, part := range parts {
		if info, err := os.Stat(path + part); err == nil {
			text += fmt.Sprintf("%s:%d:%d;", part, info.Size(), info.ModTime().UnixNano())
		}
	}
	return text
}

// copyParts copies the files of one database.
func copyParts(from, to string) error {
	for _, part := range parts {
		content, err := os.ReadFile(from + part)
		if errors.Is(err, fs.ErrNotExist) && part != "" {
			continue
		}
		if err == nil {
			err = os.WriteFile(to+part, content, 0o600)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// copyTo makes a private copy, and refuses the database of another program.
func (d database) copyTo(to string) error {
	if d.missing {
		return nil
	}
	if err := copyParts(d.path, to); err != nil {
		return err
	}
	if stamp(d.path) != d.stamp {
		return &CodeError{Code: CodeDatabaseLocked, Detail: d.path}
	}
	// SQLite reads the lost end of a cut file as zeros, and a write would keep them.
	if cut, err := cutFile("db", to); err != nil {
		return err
	} else if cut {
		return &CodeError{Code: CodeDatabaseInvalid, Detail: d.path}
	}
	for _, part := range parts {
		if content, err := os.ReadFile(to + part); err == nil && table.Match(content) {
			return nil
		}
	}
	return &CodeError{Code: CodeDatabaseInvalid, Detail: d.path}
}

// hold lets one write of Nicely at a time work on a database, because a deletion changes the indexes.
func (d database) hold(ctx context.Context) (func(), error) {
	home, _ := os.UserHomeDir()
	state := config.Locate(home, os.LookupEnv).State
	if state == "" {
		return nil, errShape
	}
	sum := sha256.Sum256([]byte(d.path))
	free, err := platform.Lock(ctx, filepath.Join(state, "buku", hex.EncodeToString(sum[:8])+".lock"), lockWait)
	switch {
	case errors.Is(err, platform.ErrLocked):
		return nil, &CodeError{Code: CodeDatabaseLocked, Detail: d.path}
	case ctx.Err() != nil:
		return nil, stopped(ctx)
	}
	return free, err
}

// private runs work with a new private folder, and removes that folder afterwards.
func private(work func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-buku-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return work(dir)
}
