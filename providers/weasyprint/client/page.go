package client

import (
	"bytes"
	"crypto/md5" // #nosec G501 -- PDF names MD5 as the checksum of an attachment, and no trust depends on it.
	"encoding/hex"
	"io"
	"os"
	"regexp"
	"unicode/utf8"
)

// declared finds the meta element that names the encoding of a page.
var declared = regexp.MustCompile(`(?i)<meta[^>]*charset`)

// pageEncoding refuses a file that is no HTML page, because weasyprint prints any bytes with exit 0.
// weasyprint reads a page without a declared encoding as windows-1252, so UTF-8 text needs the option.
func pageEncoding(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	switch {
	case err != nil:
		return nil, invalid("input", "%s", err)
	case len(bytes.TrimSpace(raw)) == 0:
		return nil, &PageError{path, "empty"}
	case bytes.HasPrefix(raw, []byte("\xff\xfe")), bytes.HasPrefix(raw, []byte("\xfe\xff")):
		return nil, nil
	case bytes.HasPrefix(raw, []byte("%PDF-")), bytes.IndexByte(raw, 0) >= 0:
		return nil, &PageError{path, "binary"}
	case declared.Match(raw), !utf8.Valid(raw):
		return nil, nil
	}
	return []string{"--encoding=utf-8"}, nil
}

func fileSum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	return sum(file)
}

func sum(r io.Reader) (string, error) {
	hash := md5.New() // #nosec G401 -- See the import.
	_, err := io.Copy(hash, r)
	return hex.EncodeToString(hash.Sum(nil)), err
}
