package client

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// format tells hunspell which parser reads the staged copy.
type format struct {
	name   string
	flags  []string
	suffix string
	packed bool
}

// Formats lists the values that --format accepts.
var Formats = []string{"auto", "text", "html", "xml", "tex", "nroff", "odf"}

var formats = map[string]format{
	"text":  {name: "text"},
	"html":  {name: "html", flags: []string{"-H"}},
	"xml":   {name: "xml", flags: []string{"-X"}},
	"tex":   {name: "tex", flags: []string{"-t"}},
	"nroff": {name: "nroff", flags: []string{"-n"}},
	// With this suffix hunspell reads flat OpenDocument text, so it never starts unzip.
	"odf": {name: "odf", flags: []string{"-O"}, suffix: ".fodt"},
}

var suffixes = map[string]string{
	".html": "html", ".htm": "html", ".xhtml": "html", ".xml": "xml", ".tex": "tex",
	".man": "nroff", ".me": "nroff", ".ms": "nroff", ".1": "nroff", ".2": "nroff", ".3": "nroff", ".4": "nroff",
	".5": "nroff", ".6": "nroff", ".7": "nroff", ".8": "nroff", ".9": "nroff",
	".odt": "odf", ".ott": "odf", ".ods": "odf", ".odp": "odf", ".odg": "odf",
	".fodt": "odf", ".fods": "odf", ".fodp": "odf", ".fodg": "odf",
}

func pickFormat(path, name string) (format, error) {
	if name == "" || name == "auto" {
		name = "text"
		if known, ok := suffixes[strings.ToLower(filepath.Ext(path))]; ok {
			name = known
		}
	}
	f, ok := formats[name]
	if !ok {
		return format{}, &UsageError{Field: "format", Detail: "unknown format " + provider.Display(name)}
	}
	return f, nil
}

func readText(path, name string) ([]byte, format, error) {
	f, err := pickFormat(path, name)
	if err != nil {
		return nil, f, err
	}
	data, err := readFile(path)
	if err != nil {
		return nil, f, err
	}
	if f.name == "odf" && bytes.HasPrefix(data, []byte("PK")) {
		f.packed = true
		if data, err = unpack(data); err != nil {
			return nil, f, &SubjectError{Code: CodeInvalidDocument, Subject: path}
		}
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, f, &SubjectError{Code: CodeInvalidText, Subject: path}
	}
	return data, f, nil
}

// unpack returns the text part of a zipped OpenDocument file.
func unpack(data []byte) ([]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	part, err := archive.Open("content.xml")
	if err != nil {
		return nil, err
	}
	defer func() { _ = part.Close() }()
	content, err := io.ReadAll(io.LimitReader(part, sizeLimit+1))
	if err == nil && len(content) > sizeLimit {
		err = errors.New("content.xml is too large")
	}
	return content, err
}

func readFile(path string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, inputError(path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	if info.Size() > sizeLimit {
		return nil, &UsageError{Field: "input", Detail: "the file is larger than 64 MB"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	return data, nil
}

func inputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &SubjectError{Code: CodeFileNotFound, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	default:
		return &UsageError{Field: "input", Detail: err.Error()}
	}
}

// readPersonal returns nil without a path. hunspell ignores a missing personal dictionary, so it is checked here.
func readPersonal(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, &SubjectError{Code: CodeInvalidText, Subject: path}
	}
	// hunspell appends to the last line when it has no line end.
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return append([]byte{}, data...), nil
}
