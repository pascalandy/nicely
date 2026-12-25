package client

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/pascalandy/nicely/sdk/platform"
)

// binaryMagic starts a binary export of ncdu -O. ncdu reads a damaged one
// without a message, so this provider refuses that format.
var binaryMagic = []byte("\xbfncduEX1")

func (s Scan) checkInputs() error {
	if s.Folder == "" {
		return Usage("not_a_folder", s.Folder)
	}
	info, err := os.Stat(s.Folder)
	if err != nil {
		return inputError(err, s.Folder, "not_a_folder")
	}
	if !info.IsDir() {
		return Usage("not_a_folder", s.Folder)
	}
	dir, err := os.Open(s.Folder)
	if err != nil {
		return inputError(err, s.Folder, "not_a_folder")
	}
	_ = dir.Close()
	if slices.Contains(s.Patterns, "") {
		return Usage("empty_pattern", "")
	}
	if s.PatternFile == "" {
		return nil
	}
	if err := platform.CheckRegularInput(s.PatternFile); err != nil {
		return inputError(err, s.PatternFile, "not_a_file")
	}
	return checkPatterns(s.PatternFile)
}

// patternBuffer is what ncdu keeps for one line of a pattern file, with its line end.
const patternBuffer = 4096

// checkPatterns refuses the long line that would stop ncdu.
func checkPatterns(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return inputError(err, path, "not_a_file")
	}
	defer func() { _ = f.Close() }()
	lines := bufio.NewReaderSize(f, patternBuffer)
	for {
		_, err := lines.ReadSlice('\n')
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.Is(err, bufio.ErrBufferFull):
			return Usage("bad_patterns", path)
		case err != nil:
			return inputError(err, path, "not_a_file")
		}
	}
}

// checkSource refuses what ncdu would wait for, and a binary export.
func checkSource(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return inputError(err, path, "not_a_file")
	}
	f, err := os.Open(path)
	if err != nil {
		return inputError(err, path, "not_a_file")
	}
	defer func() { _ = f.Close() }()
	start := make([]byte, len(binaryMagic))
	if n, _ := io.ReadFull(f, start); bytes.Equal(start[:n], binaryMagic) {
		return &Error{Code: CodeInvalidExport, Reason: "binary_export", Value: path}
	}
	return nil
}
