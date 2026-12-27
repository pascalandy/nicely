package client

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

func removed(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return errFailed
	}
	return nil
}

func matches(src string) func(io.Reader) error {
	return func(r io.Reader) error {
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		if _, err = io.Copy(h, f); err != nil {
			return err
		}
		want := string(h.Sum(nil))
		h.Reset()
		if _, err = io.Copy(h, r); err != nil {
			return err
		}
		if string(h.Sum(nil)) != want {
			return errFailed
		}
		return nil
	}
}

func downloadable(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func (s *session) download(r Request, number, src string) error {
	out := platform.FileOutput{Path: r.Args[2], Replace: r.Force}
	s.result.Target = out.Path
	if !downloadable(src) || out.Path == "-" || platform.CheckDistinctPaths(src, out.Path) != nil {
		return ErrInvalid
	}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fs.ErrExist
		}
		return ErrInvalid
	}
	if r.Dry {
		return nil
	}
	_, err := out.Publish(func(stage string) error {
		_, e := s.exec(stage, "--get-file", number, "--stdout")
		return e
	}, matches(src))
	return err
}

func (s *session) importFiles(r Request, names []string) error {
	dir := r.Args[1]
	if !directory(dir) {
		return ErrInvalid
	}
	s.result = Result{Target: dir}
	var pending []int
	for i, name := range names {
		out := platform.FileOutput{Path: dir + "/" + name}
		if _, err := os.Lstat(out.Path); err == nil {
			continue
		}
		if !downloadable(filepath.Join(s.root, name)) || out.Check() != nil {
			return ErrInvalid
		}
		pending = append(pending, i)
	}
	if r.Dry || len(pending) == 0 {
		return nil
	}
	temp, err := os.MkdirTemp("", "gphoto2-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	// Numbered staging keeps camera names out of gphoto2's pattern language.
	pattern := strings.ReplaceAll(temp, "%", "%%") + "/%n"
	if _, err = s.exec("", "--filename", pattern, "--get-all-files"); err != nil {
		return err
	}
	var saved []string
	for _, i := range pending {
		out := platform.FileOutput{Path: dir + "/" + names[i]}
		_, err = out.Publish(func(stage string) error {
			f, e := os.Open(filepath.Join(temp, strconv.Itoa(i+1)))
			if e != nil {
				return e
			}
			defer func() { _ = f.Close() }()
			dst, e := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if e != nil {
				return e
			}
			_, e = io.Copy(dst, f)
			return errors.Join(e, dst.Close())
		}, matches(filepath.Join(s.root, names[i])))
		if err != nil {
			return err
		}
		saved = append(saved, names[i])
	}
	s.result.Count = len(saved)
	s.result.Report = strings.Join(saved, "\n")
	return nil
}

func (s *session) change(r Request) error {
	arg := r.Args[1]
	name := arg
	if r.Operation == "upload-file" {
		if arg == "-" || platform.CheckRegularInput(arg) != nil {
			return ErrInvalid
		}
		name = filepath.Base(arg)
		arg = platform.FileArg(arg)
	}
	if !validName(name) {
		return ErrInvalid
	}
	target := filepath.Join(s.root, name)
	s.result = Result{Target: target, Count: 1, Report: name}
	info, err := os.Lstat(target)
	if r.Operation == "rmdir" {
		if err != nil || !info.IsDir() {
			return ErrInvalid
		}
		entries, e := os.ReadDir(target)
		if e != nil || len(entries) > 0 {
			return ErrInvalid
		}
		if !r.Force {
			return ErrConfirm
		}
	} else if err == nil {
		return ErrOccupied
	} else if !errors.Is(err, fs.ErrNotExist) {
		return ErrInvalid
	}
	if r.Dry {
		return nil
	}
	if _, err = s.exec("", "--"+r.Operation+"="+arg); err != nil {
		return err
	}
	switch r.Operation {
	case "rmdir":
		return removed(target)
	case "mkdir":
		if !directory(target) {
			return errFailed
		}
	case "upload-file":
		f, e := os.Open(target)
		if e != nil {
			return e
		}
		defer func() { _ = f.Close() }()
		return matches(r.Args[1])(f)
	}
	return nil
}
