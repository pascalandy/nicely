package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid    contract.Code = "MONOLITH_INPUT_INVALID"
	CodeAssetMissing    contract.Code = "MONOLITH_ASSET_MISSING"
	CodeAssetUnreadable contract.Code = "MONOLITH_ASSET_UNREADABLE"
	CodeOutputConflict  contract.Code = "MONOLITH_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// PageError reports a page or a script that monolith cannot save well. Cause ends a catalog ID.
type PageError struct{ Path, Cause string }

func (e *PageError) Error() string { return "bad page: " + e.Path }

// UnreadableError reports an asset without read permission.
type UnreadableError struct{ Path string }

func (e *UnreadableError) Error() string { return "unreadable asset: " + e.Path }

// MissingError reports local assets that the page would lose. First names one of them.
type MissingError struct {
	Count int
	First string
}

func (e *MissingError) Error() string { return "assets are missing" }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// pageErrors holds the stderr texts of sources/monolith-lost-files.txt that blame the page.
var pageErrors = []struct{ text, cause string }{
	{"thread 'main' has overflowed its stack\n", "loop"},
	{"called `Result::unwrap()` on an `Err` value: ()\n", "host"},
	{"called `Option::unwrap()` on a `None` value\n", "address"},
}

var threadNumber = regexp.MustCompile(`thread 'main' \([0-9]+\) `)

// unreadable starts the panic on a file without read permission, in sources/monolith-inputs.txt.
const unreadable = "\nunable to read file: "

func mapStderr(input string, stderr []byte) error {
	// The identity of the thread stands between its name and the text.
	text := threadNumber.ReplaceAllString(string(stderr), "thread 'main' ")
	for _, row := range pageErrors {
		if strings.Contains(text, row.text) {
			return &PageError{input, row.cause}
		}
	}
	if strings.Contains(text, unreadable) {
		before, _, _ := strings.Cut(text, "\nthread 'main' ")
		lines := strings.Split(strings.TrimSpace(before), "\n")
		return &UnreadableError{filePath(lines[len(lines)-1])}
	}
	return errors.New("monolith failed")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}

// runLog holds the files that monolith names on stderr. files has paths, and missing has URLs.
type runLog struct {
	folder         string
	files, missing map[string]bool
}

// lostFile holds the ends of the lines on a file that monolith leaves out with exit 0, in sources/monolith-lost-files.txt.
var lostFile = []string{" (file not found)", " (is a directory)", " (security error)"}

// readLog reads one URL per line. The first one is the page.
func readLog(stderr []byte) runLog {
	log := runLog{files: map[string]bool{}, missing: map[string]bool{}}
	for line := range bytes.Lines(stderr) {
		address := strings.TrimSuffix(string(line), "\n")
		if !strings.HasPrefix(address, "file://") {
			continue
		}
		lost := false
		for _, end := range lostFile {
			if name, found := strings.CutSuffix(address, end); found {
				log.missing[withoutFragment(name)], lost = true, true
			}
		}
		switch {
		case lost:
		case log.folder == "":
			log.folder = filepath.Dir(filePath(address))
		default:
			log.files[filePath(address)] = true
		}
	}
	return log
}

func withoutFragment(address string) string {
	address, _, _ = strings.Cut(address, "#")
	return address
}

// filePath gives the path of a file URL.
func filePath(address string) string {
	if u, err := url.Parse(address); err == nil && u.Path != "" {
		return u.Path
	}
	return address
}

// real follows the links of a path.
func real(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	return path
}

func (l runLog) outside() int {
	count := 0
	folder := strings.TrimSuffix(real(l.folder), "/") + "/"
	for path := range l.files {
		if !strings.HasPrefix(real(path), folder) {
			count++
		}
	}
	return count
}

func (l runLog) firstMissing(other string) string {
	if len(l.missing) == 0 {
		return other
	}
	return filePath(slices.Min(slices.Collect(maps.Keys(l.missing))))
}
