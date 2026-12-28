package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// ErrOutputChanged reports a conflict after replacement was already authorized.
var ErrOutputChanged = errors.New("output changed during publication")

// FileOutput publishes one nonempty local file. The caller checks protected inputs
// and sets Replace only after the user authorizes overwriting the destination.
type FileOutput struct {
	Path    string
	Replace bool
}

// Check inspects the destination without creating files. Publication remains pending.
func (o FileOutput) Check() error {
	root, _, err := o.parent()
	if root != nil {
		_ = root.Close()
	}
	return err
}

// Split preserves the filesystem meaning of a symlink followed by "..".
func (o FileOutput) parent() (*os.Root, fs.FileInfo, error) {
	dir, name := filepath.Split(o.Path)
	if name == "" || name == "." || name == ".." {
		return nil, nil, &os.PathError{Op: "publish", Path: o.Path, Err: fs.ErrInvalid}
	}
	if dir == "" {
		dir = "./"
	}
	if dir[0] == '-' {
		dir = "./" + dir
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return root, nil, nil
	}
	if err == nil && o.Replace && info.Mode().IsRegular() {
		return root, info, nil
	}
	_ = root.Close()
	if err == nil {
		cause := fs.ErrExist
		if !info.Mode().IsRegular() {
			cause = fs.ErrInvalid
		}
		err = &os.PathError{Op: "publish", Path: o.Path, Err: cause}
	}
	return nil, nil, err
}

// Publish gives produce a private, unused file name. It must finish all writes
// before it returns. Verify must check the complete content, including its format.
// Verify must consume every byte and reject unexpected trailing content.
// A competing create returns fs.ErrExist unless Replace is set. A conflict
// with an authorized replacement returns ErrOutputChanged: any change of the
// old file since the start of Publish, its metadata included. Another program
// can still change it between that last look and the rename.
func (o FileOutput) Publish(produce func(string) error, verify func(io.Reader) error) (int64, error) {
	return o.PublishContext(context.Background(), produce, verify)
}

// PublishContext extends Publish to the request's prepared destinations and cancellation.
func (o FileOutput) PublishContext(ctx context.Context, produce func(string) error, verify func(io.Reader) error) (int64, error) {
	return o.publish(ctx, produce, verify, rootMoves)
}

func (o FileOutput) publish(ctx context.Context, produce func(string) error, verify func(io.Reader) error, moves func(*os.Root) stageMoves) (int64, error) {
	if produce == nil || verify == nil {
		return 0, fs.ErrInvalid
	}
	root, old, err := o.parent()
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	if p, _ := ctx.Value(outputKey{}).(*preparedOutputs); p != nil {
		path, err := entryPath(o.Path)
		if err != nil {
			return 0, err
		}
		if err := p.check(StagedFile{Path: o.Path, Before: old}, path); err != nil {
			return 0, err
		}
	}
	_, name := filepath.Split(o.Path)
	dir := ".ncly-" + rand.Text()
	if err := root.Mkdir(dir, 0o700); err != nil {
		return 0, err
	}
	defer func() { _ = root.RemoveAll(dir) }()
	stage := dir + "/result" + filepath.Ext(name)
	if err := produce(root.Name() + stage); err != nil {
		return 0, err
	}
	// A program can replace its output inode or copy the input permissions.
	// Publish only a separate, verified copy created under our own umask.
	copyName := dir + "/verified-" + rand.Text()
	size, err := verifiedCopy(root, stage, copyName, old, verify)
	if err != nil {
		return 0, err
	}
	if err := CheckPreparedOutputs(ctx); err != nil {
		return 0, err
	}
	if old != nil {
		current, statErr := root.Lstat(name)
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return 0, statErr
		}
		if statErr != nil || !Unchanged(old, current) {
			return 0, &os.PathError{Op: "replace", Path: o.Path, Err: ErrOutputChanged}
		}
		err = root.Rename(copyName, name)
	} else {
		err = o.publishNew(moves(root), copyName, name)
	}
	if err != nil {
		return 0, err
	}
	return size, nil
}

// rootMoves keeps every step inside root, so a renamed parent cannot redirect the output.
func rootMoves(root *os.Root) stageMoves {
	return stageMoves{link: root.Link, lstat: root.Lstat, replace: root.Rename, discard: root.Remove, create: root.OpenFile}
}

// publishNew never replaces a file of another program. Without hard links, as on exFAT, it reserves the name first.
func (o FileOutput) publishNew(moves stageMoves, from, to string) error {
	err := moves.link(from, to)
	if noHardLinks(err) {
		// The refusal of the link is expected here. Joined to a later error, its EPERM would look like a denied permission.
		if err = moves.moveReserved(from, to); err != nil && !errors.Is(err, fs.ErrExist) && !errors.Is(err, ErrOutputChanged) {
			return &os.PathError{Op: "publish", Path: o.Path, Err: err}
		}
	}
	if errors.Is(err, fs.ErrExist) || errors.Is(err, ErrOutputChanged) {
		return o.conflict(err)
	}
	return err
}

// conflict names a competing create as the caller expects it. A write into the reservation is one too.
func (o FileOutput) conflict(err error) error {
	cause := fs.ErrExist
	if o.Replace {
		cause = ErrOutputChanged
	}
	if errors.Is(err, cause) {
		cause = err
	}
	return &os.PathError{Op: "publish", Path: o.Path, Err: cause}
}

// AfterReplace gives the information to compare path with, once the caller replaced another file.
// Pass the earlier information of both files. They can be two names of one file, and replacing one
// name changes the change time that the other shows. Unchanged would then take the caller's own write
// for another program's. AfterReplace returns the current information of path when both were one file
// and only the change time differs. Otherwise it returns was.
func AfterReplace(path string, was, replaced fs.FileInfo) fs.FileInfo {
	if was == nil || replaced == nil || !os.SameFile(was, replaced) {
		return was
	}
	now, err := os.Stat(path)
	if err != nil || !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime()) {
		return was
	}
	return now
}

// Unchanged reports whether a file is still as it was at an earlier look. The inode alone misses a
// write in place, and a new file that got the inode of the old one. The change time alone catches both,
// even with the same size and modification time. The other fields serve a file system without it.
func Unchanged(old, current fs.FileInfo) bool {
	return os.SameFile(old, current) && old.Mode() == current.Mode() && old.Size() == current.Size() &&
		old.ModTime().Equal(current.ModTime()) && changeTime(old) == changeTime(current)
}

func verifiedCopy(root *os.Root, stage, dst string, old fs.FileInfo, verify func(io.Reader) error) (int64, error) {
	info, err := root.Lstat(stage)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, fs.ErrInvalid
	}
	src, err := root.OpenFile(stage, os.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = src.Close() }()
	opened, err := src.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return 0, fs.ErrInvalid
	}
	f, err := root.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o666)
	if err != nil {
		return 0, err
	}
	defer func() {
		if f != nil {
			_ = f.Close()
		}
	}()
	n, err := io.CopyN(f, src, info.Size())
	if err != nil {
		return 0, err
	}
	content := io.NewSectionReader(f, 0, n)
	if err := verify(struct{ io.Reader }{content}); err != nil {
		return 0, err
	}
	if position, err := content.Seek(0, io.SeekCurrent); err != nil || position != n {
		return 0, io.ErrUnexpectedEOF
	}
	if old != nil {
		if err := f.Chmod(old.Mode().Perm()); err != nil {
			return 0, err
		}
	}
	snapshot, err := f.Stat()
	if err != nil {
		return 0, err
	}
	err = f.Close()
	f = nil
	if err != nil {
		return 0, err
	}
	current, err := root.Lstat(dst)
	if err != nil || !os.SameFile(snapshot, current) || current.Size() != n {
		return 0, fs.ErrInvalid
	}
	return n, nil
}
