package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

type lists map[string]string

var filename = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*\.txt$`)

func load(dir string) (lists, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	data := lists{"done.txt": "", "report.txt": ""}
	left := 512 * 1024
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".txt") {
			continue
		}
		path := dir + "/" + n
		info, err := e.Info()
		if err != nil || !filename.MatchString(n) || !info.Mode().IsRegular() || info.Size() > int64(left) || platform.CheckRegularInput(path) != nil {
			return nil, fs.ErrInvalid
		}
		b, err := os.ReadFile(path)
		left -= len(b)
		if err != nil || left < 0 || !utf8.Valid(b) || strings.ContainsAny(string(b), "\x00\r") || len(b) > 0 && b[len(b)-1] != '\n' {
			return nil, fs.ErrInvalid
		}
		data[n] = string(b)
	}
	if _, ok := data["todo.txt"]; !ok {
		return nil, fs.ErrInvalid
	}
	return data, nil
}

func (d lists) save(dir string) error {
	for n, s := range d {
		if err := os.WriteFile(dir+"/"+n, []byte(s), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func destination(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	parent, name := filepath.Split(path)
	if name == "" || name == "-" {
		return fs.ErrInvalid
	}
	if parent == "" {
		parent = "."
	}
	info, err := os.Stat(parent)
	if err != nil || !info.IsDir() {
		return fs.ErrInvalid
	}
	return nil
}

// Publish the complete set in one no-replace rename, including an empty todo.txt.
func (d lists) publish(path string) error {
	parent, _ := filepath.Split(path)
	if parent == "" {
		parent = "."
	}
	stage, err := os.MkdirTemp(parent, ".tasks-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err = d.save(stage); err != nil {
		return err
	}
	return publish(stage, path)
}
