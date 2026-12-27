package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Apply runs the tool on private links of the files, checks what it did, and publishes the new names.
// A link never replaces a file. Each file keeps its old or its new name at every moment, even after a crash.
func (c Client) Apply(ctx context.Context, call provider.Call, p Plan) error {
	if err := p.Consent(); err != nil {
		return err
	}
	if len(p.Changes) == 0 {
		return nil
	}
	s := stage{plan: p}
	defer s.remove()
	if err := s.fill(); err != nil {
		return err
	}
	files := make([]string, len(p.Changes))
	for i, change := range p.Changes {
		files[i] = s.path(change, change.From)
	}
	program := c.program(p.request.arguments(p.expression, files, false))
	program.DiscardStdout = true
	if _, err := c.run(ctx, call, program, p.request.Rule); err != nil {
		return err
	}
	for _, change := range p.Changes {
		if err := s.verify(change); err != nil {
			return err
		}
	}
	return s.publish()
}

// stage holds one private folder in each folder of the inputs, so that a link stays on one file system.
// Each change has its own folder in it, so that no change can touch the file of another one.
type stage struct {
	plan Plan
	dirs []string
	// allowed holds the permission bits that the umask leaves to a new file.
	allowed fs.FileMode
}

func (s *stage) folder(c Change) string { return s.dirs[c.folder] + "/" + strconv.Itoa(c.index) }

func (s *stage) path(c Change, name string) string { return s.folder(c) + "/" + filepath.Base(name) }

func (s *stage) remove() {
	for _, dir := range s.dirs {
		_ = os.RemoveAll(dir)
	}
}

func (s *stage) fill() error {
	for _, f := range s.plan.folders {
		dir := f.prefix + ".ncly-" + rand.Text()
		if err := os.Mkdir(dir, 0o700); err != nil {
			return fileError(f.prefix+".", err)
		}
		s.dirs = append(s.dirs, dir)
	}
	for _, c := range s.plan.Changes {
		if err := s.prepare(c); err != nil {
			return err
		}
	}
	return nil
}

func (s *stage) prepare(c Change) error {
	dir := s.folder(c)
	if err := os.Mkdir(dir, 0o777); err != nil {
		return fileError(c.From, err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fileError(c.From, err)
	}
	s.allowed = info.Mode().Perm()
	if err := s.link(c, c.From, c.source); err != nil || !c.Occupied {
		return err
	}
	if err := s.link(c, c.To, c.old); err != nil {
		return err
	}
	// The tool counts from the highest backup that it sees. An empty file stands for that one.
	number, err := strconv.Atoi(strings.Trim(strings.TrimPrefix(c.Backup, c.To), ".~"))
	if s.plan.request.HasSuffix || err != nil || number < 2 {
		return nil
	}
	highest := s.path(c, c.To+".~"+strconv.Itoa(number-1)+"~")
	if highest == s.path(c, c.From) {
		return nil
	}
	// O_EXCL never opens a link of a file of the user.
	f, err := os.OpenFile(highest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fileError(c.To, err)
	}
	return f.Close()
}

func (s *stage) link(c Change, path string, want fs.FileInfo) error {
	private := s.path(c, path)
	if err := os.Link(path, private); err != nil {
		return fileError(path, err)
	}
	if !same(private, want) {
		return conflict(path)
	}
	return nil
}

func same(path string, want fs.FileInfo) bool {
	info, err := os.Lstat(path)
	return err == nil && os.SameFile(info, want)
}

func missing(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// verify checks the work of the tool, which exits 0 after some failures.
func (s *stage) verify(c Change) error {
	from, to := s.path(c, c.From), s.path(c, c.To)
	ok := false
	switch s.plan.request.Mode {
	case Link:
		ok = same(from, c.source) && same(to, c.source)
	case Copy:
		info, err := os.Lstat(to)
		ok = err == nil && info.Mode().IsRegular() && same(from, c.source) && !os.SameFile(info, c.source) && equal(from, to)
		if ok {
			// The tool gives a copy the permissions of a new file. A private file must stay private.
			ok = os.Chmod(to, c.source.Mode().Perm()&s.allowed) == nil
		}
	default:
		ok = missing(from) && same(to, c.source) && (!c.Occupied || same(s.path(c, c.Backup), c.old))
	}
	if !ok {
		return &RuntimeError{Detail: "perl-rename did not produce " + c.To}
	}
	return nil
}

func equal(first, second string) bool {
	a, err := os.Open(first)
	if err != nil {
		return false
	}
	defer func() { _ = a.Close() }()
	b, err := os.Open(second)
	if err != nil {
		return false
	}
	defer func() { _ = b.Close() }()
	left, right := make([]byte, 1<<16), make([]byte, 1<<16)
	for {
		n, errA := io.ReadFull(a, left)
		m, errB := io.ReadFull(b, right)
		if !bytes.Equal(left[:n], right[:m]) {
			return false
		}
		if errA != nil || errB != nil {
			end := func(err error) bool { return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) }
			return end(errA) && end(errB)
		}
	}
}

// publish first adds each new name, which a failure takes back. Only then it removes or replaces an old name.
func (s *stage) publish() error {
	var added [][2]string
	for _, c := range s.plan.Changes {
		name := c.To
		if c.Occupied {
			name = c.Backup
		}
		private := s.path(c, name)
		if err := os.Link(private, name); err != nil {
			for _, pair := range added {
				if info, statErr := os.Lstat(pair[0]); statErr == nil && same(pair[1], info) {
					_ = os.Remove(pair[1])
				}
			}
			if errors.Is(err, fs.ErrExist) {
				return conflict(name)
			}
			return fileError(name, err)
		}
		added = append(added, [2]string{private, name})
	}
	if mode := s.plan.request.Mode; mode == Copy || mode == Link {
		return nil
	}
	for _, c := range s.plan.Changes {
		if c.Occupied {
			if !same(c.To, c.old) {
				return conflict(c.To)
			}
			// stagedreplace: Planning records the destination after the preview. Publication links that inode to an exclusive backup and rechecks it.
			if err := os.Rename(s.path(c, c.To), c.To); err != nil {
				return conflict(c.To)
			}
		}
		if !same(c.From, c.source) || os.Remove(c.From) != nil {
			return conflict(c.From)
		}
	}
	return nil
}
