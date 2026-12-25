package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Member is one file, folder or link of an archive.
type Member struct {
	Name     string `json:"name"`
	Mode     int64  `json:"mode"`
	Modified int64  `json:"modified"`
	Size     int64  `json:"size"`
}

// Members lists an archive.
type Members struct {
	Members []Member `json:"members"`
	Count   int      `json:"count"`
}

// Archived describes a new archive.
type Archived struct {
	Written
	Count int `json:"count"`
}

const (
	modeType    = 0o170000
	modeRegular = 0o100000
)

// inside refuses a path that leaves the folder where the archive is extracted.
func inside(path string) error {
	if !filepath.IsLocal(path) || path[0] == '-' || slices.Contains(strings.Split(path, "/"), "..") {
		return invalid("member", "a member name must be a relative path without .. or a first hyphen")
	}
	return nil
}

func checkMembers(paths []string) error {
	for _, path := range paths {
		if err := inside(path); err != nil {
			return err
		}
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return fail(CodeFileNotFound, "file_not_found", path)
		} else if err != nil {
			return invalid("member", "%s", err)
		}
	}
	return nil
}

func (c Client) members(ctx context.Context, call provider.Call, file, input string) (Members, error) {
	res := Members{Members: []Member{}}
	sql := "SELECT name, mode, mtime AS modified, max(sz, 0) AS size FROM sqlar ORDER BY name"
	// The caller gave no SQL, but a missing table sqlar has its own code.
	err := c.objects(ctx, call, file, input, sql, &res.Members)
	var shape *shapeError
	if errors.As(err, &shape) && shape.line == "no such table: sqlar" {
		err = fail(CodeNotArchive, "not_archive", input)
	}
	res.Count = len(res.Members)
	return res, err
}

// ListArchive reads the table that .archive --list reads.
func (c Client) ListArchive(ctx context.Context, call provider.Call, archive string) (Members, error) {
	if err := checkFile(archive); err != nil {
		return Members{}, err
	}
	return c.members(ctx, call, local(archive), archive)
}

// CreateArchive puts files and folders in a new archive.
func (c Client) CreateArchive(ctx context.Context, call provider.Call, paths []string, t Target) (Archived, error) {
	var res Archived
	if err := checkMembers(paths); err != nil {
		return res, err
	}
	var err error
	res.Written, err = c.publish(t, paths, func(_, file string) error {
		if _, err := c.run(ctx, call, session{db: file, input: paths[0], write: true, steps: []step{dot(".archive --create", paths...)}}); err != nil {
			return err
		}
		list, err := c.members(ctx, call, file, t.Output)
		if err != nil {
			return err
		}
		res.Count = list.Count
		return holds(list, paths)
	})
	return res, ownFailure(err)
}

func holds(list Members, paths []string) error {
	for _, path := range paths {
		if !slices.ContainsFunc(list.Members, func(m Member) bool { return filepath.Clean(m.Name) == filepath.Clean(path) }) {
			return errShape
		}
	}
	return nil
}

// ExtractArchive publishes one regular file of an archive.
func (c Client) ExtractArchive(ctx context.Context, call provider.Call, archive, member string, t Target) (Written, error) {
	if err := inside(member); err != nil {
		return Written{Output: t.Output}, err
	}
	return c.fromDatabase(ctx, call, archive, t, func(dir, file string) error {
		list, err := c.members(ctx, call, local(archive), archive)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(list.Members, func(m Member) bool { return m.Name == member })
		if at < 0 {
			return fail(CodeNotFound, "not_found", member)
		}
		if list.Members[at].Mode&modeType != modeRegular {
			return invalid("member", "the member is no regular file")
		}
		folder := filepath.Join(dir, "members")
		if err := os.Mkdir(folder, 0o700); err != nil {
			return err
		}
		if _, err := c.run(ctx, call, session{db: local(archive), input: archive, steps: []step{dot(".archive --extract --directory", folder, member)}}); err != nil {
			return err
		}
		from := filepath.Join(folder, member)
		info, err := os.Lstat(from)
		if err != nil || !info.Mode().IsRegular() || info.Size() != list.Members[at].Size {
			return errors.Join(errShape, err)
		}
		_, err = copyFile(from, file)
		return err
	})
}

// ArchiveChange adds, updates or removes members of an existing archive.
type ArchiveChange struct {
	Change
	Names       []string
	Remove      bool
	ChangedOnly bool
}

// ChangeArchive changes the members. Changes holds the number of members afterwards.
func (c Client) ChangeArchive(ctx context.Context, call provider.Call, r ArchiveChange) (Changed, error) {
	res := Changed{Database: r.DB}
	if err := checkFile(r.DB); err != nil {
		return res, err
	}
	action := ".archive --insert"
	if r.ChangedOnly {
		action = ".archive --update"
	}
	if r.Remove {
		action = ".archive --remove"
		for _, name := range r.Names {
			if name == "" || name[0] == '-' {
				return res, invalid("member", "bad member name")
			}
		}
	} else if err := checkMembers(r.Names); err != nil {
		return res, err
	}
	if !r.Force {
		return res, &OverwriteRequiredError{r.DB}
	}
	// .archive --insert makes any database an archive, so read the members first.
	list, err := c.members(ctx, call, local(r.DB), r.DB)
	if err != nil {
		return res, err
	}
	for _, name := range r.Names {
		if r.Remove && !slices.ContainsFunc(list.Members, func(m Member) bool { return m.Name == name }) {
			return res, fail(CodeNotFound, "not_found", name)
		}
	}
	err = private(func(dir string) error {
		res, err = c.change(ctx, call, r.Change, dir, valued([]step{dot(action, r.Names...)}, "SELECT count(*) FROM sqlar"))
		return err
	})
	return res, ownFailure(err)
}
