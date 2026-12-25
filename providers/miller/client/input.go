package client

import (
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// compressions maps each value of --decompress to the option of Miller and the extensions that Miller reads by itself.
var compressions = map[string]struct {
	option, ext string
	open        func(io.Reader) (io.Reader, error)
}{
	"gzip":  {"--gzin", ".gz", func(r io.Reader) (io.Reader, error) { return gzip.NewReader(r) }},
	"bzip2": {"--bz2in", ".bz2", func(r io.Reader) (io.Reader, error) { return bzip2.NewReader(r), nil }},
	"zlib":  {"--zin", ".z", func(r io.Reader) (io.Reader, error) { return zlib.NewReader(r) }},
}

func compressedExt(path string) string {
	for _, ext := range []string{".gz", ".bz2", ".z", ".zst", ".zstd"} {
		if strings.HasSuffix(path, ext) {
			return ext
		}
	}
	return ""
}

// checkFile accepts a readable regular file, and reads a compressed one to its end.
// mlr 6.25.0 never stops on a truncated bzip2 or Zstandard file, so such a file must not reach it.
func checkFile(path, compression string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return &Error{Code: CodeFileNotFound, Path: path}
		case errors.Is(err, fs.ErrPermission):
			return &Error{Code: CodePermissionDenied, Path: path}
		}
		return usage("input", path)
	}
	ext := compressedExt(path)
	if ext == ".zst" || ext == ".zstd" {
		return usage("zstd", path)
	}
	if open := opener(path, compression); open != nil {
		return checkCompressed(path, open)
	}
	return nil
}

// opener returns the reader of a compressed file, or nil for a plain file.
func opener(path, compression string) func(io.Reader) (io.Reader, error) {
	for name, c := range compressions {
		if compression == name || compression == "" && compressedExt(path) == c.ext {
			return c.open
		}
	}
	return nil
}

func checkCompressed(path string, open func(io.Reader) (io.Reader, error)) error {
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	r, err := open(bufio.NewReader(f))
	if err == nil {
		_, err = io.Copy(io.Discard, r)
	}
	if err != nil {
		return &Error{Code: CodeInvalidInput, Path: path, Detail: "the compressed data is damaged or cut short"}
	}
	return nil
}

// lineEnds holds the ending that each mode of termcvt reads.
var lineEnds = map[string]string{"lf2crlf": "\n", "lf2cr": "\n", "crlf2lf": "\r\n", "crlf2cr": "\r\n", "cr2lf": "\r", "cr2crlf": "\r"}

// checkLastLine refuses a file whose last line has another ending, because mlr termcvt drops that line and exits 0.
func checkLastLine(path, mode string) error {
	want := lineEnds[mode]
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return drift(err.Error())
	}
	tail := make([]byte, len(want))
	if info.Size() == 0 {
		return &Error{Code: CodeEmptyOutput}
	}
	if start := info.Size() - int64(len(want)); start >= 0 {
		if _, err := f.ReadAt(tail, start); err != nil {
			return drift(err.Error())
		}
	}
	if string(tail) != want {
		return &Error{Code: CodeInvalidInput, Path: path, Detail: "the last line has another line ending", Hint: "line_end"}
	}
	return nil
}

var hexByte = regexp.MustCompile(`^(0[xX])?[0-9A-Fa-f]{1,2}$`)

// checkHex refuses text that mlr unhex cannot read, or would cut to one byte.
func checkHex(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return drift(err.Error())
	}
	defer func() { _ = f.Close() }()
	words := bufio.NewScanner(f)
	words.Split(bufio.ScanWords)
	for words.Scan() {
		if !hexByte.MatchString(words.Text()) {
			return &Error{Code: CodeInvalidInput, Path: path, Detail: "not a byte in hexadecimal: " + words.Text(), Hint: "hex"}
		}
	}
	if words.Err() != nil {
		return &Error{Code: CodeInvalidInput, Path: path, Detail: words.Err().Error(), Hint: "hex"}
	}
	return nil
}
