// Package client runs vdirsyncer on private copies of local collections.
package client

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

var (
	ErrInput  = errors.New("invalid local pair")
	ErrOutput = errors.New("unavailable output")
	ErrResult = errors.New("unexpected vdirsyncer result")
)

type Pair struct {
	Root, Extension string
	Left, Right     int
}

// Resolve the physical parent before joining paths. In particular a symlink
// followed by .. must be walked, even if the parent appears redundant.
func physical(path string) (string, error) {
	if path == "" || path == "-" {
		return "", ErrInput
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(p)
}

func destination(input, output string) (string, error) {
	dir, name := filepath.Split(output)
	if dir == "" {
		dir = "."
	}
	parent, err := physical(dir)
	if err != nil || name == "" || name == "." || name == ".." || name == "-" {
		return "", ErrOutput
	}
	info, err := os.Stat(parent)
	if err != nil || !info.IsDir() || parent == input || strings.HasPrefix(parent, input+"/") {
		return "", ErrOutput
	}
	path := filepath.Join(parent, name)
	if _, err = os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return "", ErrOutput
	}
	return path, nil
}

// Inspect accepts only the pair layout. Never copy links, hooks, or configs.
func Inspect(path string) (Pair, error) {
	root, err := physical(path)
	if err != nil || !utf8.ValidString(root) {
		return Pair{}, ErrInput
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Pair{}, ErrInput
	}
	p := Pair{Root: root}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || (name != "left" && name != "right" && name != "status") {
			return Pair{}, ErrInput
		}
	}
	for _, name := range []string{"left", "right", "status"} {
		dir := filepath.Join(root, name)
		files, err := os.ReadDir(dir)
		if name == "status" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Pair{}, ErrInput
		}
		for _, f := range files {
			file := filepath.Join(dir, f.Name())
			if !f.Type().IsRegular() || platform.CheckRegularInput(file) != nil {
				return Pair{}, ErrInput
			}
			if name == "status" {
				switch f.Name() {
				case "demo.collections", "demo.items", "demo.metadata":
					continue
				}
				return Pair{}, ErrInput
			}
			switch f.Name() {
			case "displayname", "color", "description":
				continue
			}
			ext := filepath.Ext(file)
			if (ext != ".ics" && ext != ".vcf") || (p.Extension != "" && p.Extension != ext) || strings.HasPrefix(f.Name(), ".") || !validItem(file, ext) {
				return Pair{}, ErrInput
			}
			p.Extension = ext
			if name == "left" {
				p.Left++
			} else {
				p.Right++
			}
		}
	}
	if p.Extension == "" {
		p.Extension = ".ics"
	}
	return p, nil
}

func validItem(path, ext string) bool {
	data, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(data) {
		return false
	}
	kind := "VCALENDAR"
	if ext == ".vcf" {
		kind = "VCARD"
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	return len(lines) > 2 && string(bytes.TrimSpace(lines[0])) == "BEGIN:"+kind && string(lines[len(lines)-1]) == "END:"+kind
}
