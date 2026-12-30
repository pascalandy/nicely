package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

type calendar struct {
	lists map[string]bool
	files map[string]string
}

var safeName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$`)

func load(root string) (calendar, error) {
	data := calendar{map[string]bool{}, map[string]string{}}
	dirs, err := os.ReadDir(root)
	if err != nil || len(dirs) == 0 || len(dirs) > 64 {
		return data, fs.ErrInvalid
	}
	left := int64(4 << 20)
	for _, dir := range dirs {
		name := dir.Name()
		if !dir.IsDir() || !safeName.MatchString(name) {
			return data, fs.ErrInvalid
		}
		data.lists[name] = true
		entries, err := os.ReadDir(root + "/" + name)
		if err != nil {
			return data, err
		}
		for _, e := range entries {
			key := name + "/" + e.Name()
			path := root + "/" + key
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > left || !safeName.MatchString(e.Name()) || !strings.HasSuffix(key, ".ics") || platform.CheckRegularInput(path) != nil {
				return data, fs.ErrInvalid
			}
			b, err := os.ReadFile(path)
			left -= int64(len(b))
			s := string(b)
			if err != nil || left < 0 || !utf8.Valid(b) || strings.Count(strings.ToUpper(s), "BEGIN:VTODO") != 1 || !strings.HasSuffix(strings.TrimSpace(s), "END:VCALENDAR") {
				return data, fs.ErrInvalid
			}
			data.files[key] = s
		}
	}
	return data, nil
}

func (d calendar) save(root string) error {
	for list := range d.lists {
		if err := os.Mkdir(root+"/"+list, 0o700); err != nil {
			return err
		}
	}
	for key, s := range d.files {
		if err := os.WriteFile(root+"/"+key, []byte(s), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func parent(path string) string {
	p, _ := filepath.Split(path)
	if p == "" {
		return "."
	}
	return p
}

func destinationShape(input, output string) error {
	_, name := filepath.Split(output)
	a, err := os.Stat(strings.TrimRight(input, "/") + "/..")
	if err != nil {
		return err
	}
	b, err := os.Stat(parent(output))
	if err != nil || !os.SameFile(a, b) || name == "" || name == "-" || name == "." || name == ".." {
		return fs.ErrInvalid
	}
	return nil
}

func destinationOccupied(output string) error {
	if _, err := os.Lstat(output); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (d calendar) publish(path string) error {
	stage, err := os.MkdirTemp(parent(path), ".todoman-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err = d.save(stage); err != nil {
		return err
	}
	return publish(stage, path)
}

// The generated UID stays in the file. A predictable filename makes the snapshot portable.
func (d calendar) renameAddition(key, list string) {
	for i := 1; ; i++ {
		name := fmt.Sprintf("%s/task-%d.ics", list, i)
		if _, exists := d.files[name]; !exists {
			d.files[name] = d.files[key]
			delete(d.files, key)
			return
		}
	}
}
