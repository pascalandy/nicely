package client

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

// separator starts each record of application/json-seq.
const separator = 0x1e

// checkFile accepts a readable regular file of UTF-8 text, and returns its last character.
// jq replaces invalid UTF-8 without a warning, so the client refuses it first.
func checkFile(path string) (rune, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return 0, &FileNotFoundError{Path: path}
		case errors.Is(err, fs.ErrPermission):
			return 0, &PermissionDeniedError{Path: path}
		default:
			return 0, &UsageError{Hint: "input", Detail: path}
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, &RuntimeError{Err: err}
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReaderSize(f, 64*1024)
	var last rune
	for {
		c, size, err := r.ReadRune()
		if errors.Is(err, io.EOF) {
			return last, nil
		}
		if err != nil {
			return 0, &RuntimeError{Err: err}
		}
		if c == utf8.RuneError && size == 1 {
			return 0, &InvalidInputError{Path: path, Detail: "the text is not UTF-8"}
		}
		last = c
	}
}

// joins reports whether a file that ends with last can run into the next file.
// jq reads all files as one stream, so the files 1 and 2 give the value 12.
func joins(last rune) bool {
	switch last {
	case 0, ' ', '\t', '\r', '\n', '}', ']', '"':
		return false
	}
	return true
}

// checkSeqFile refuses a damaged record, which jq --seq drops while it exits 0.
func checkSeqFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	defer func() { _ = f.Close() }()
	if _, err := readRecords(f); err != nil {
		return &InvalidInputError{Path: path, Detail: err.Error()}
	}
	return nil
}

// readRecords counts the records of application/json-seq.
// Each one is a separator, one JSON text, and a line break.
func readRecords(r io.Reader) (int64, error) {
	in := bufio.NewReader(r)
	first, err := in.ReadByte()
	if errors.Is(err, io.EOF) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if first != separator {
		return 0, errors.New("a record does not start with the RS character")
	}
	for count := int64(1); ; count++ {
		record, err := in.ReadBytes(separator)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		last := err != nil
		record = bytes.TrimSuffix(record, []byte{separator})
		if !bytes.HasSuffix(record, []byte("\n")) || !json.Valid(record) {
			return 0, errors.New("a record is damaged or cut short")
		}
		if last {
			return count, nil
		}
	}
}
