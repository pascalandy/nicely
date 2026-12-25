package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
)

const sidecarLimit = 32 << 20

// binaryElements hold bytes. mkvmerge replaces a text in them that starts with @ with the content of that file.
var binaryElements = map[string]bool{
	"Binary": true, "ChapterProcessPrivate": true, "ChapterProcessData": true, "ChapterSegmentUID": true,
}

// bytesInText finds the start of such an element in a text that is no XML.
var bytesInText = regexp.MustCompile(`(?i)<[^>]*(Binary|ChapterProcess|ChapterSegmentUID)`)

// sidecars keeps private copies of the text files of a call, so mkvmerge reads what the client checked.
type sidecars struct {
	dir string
	// names holds each copy, then the path that the caller gave.
	names []string
}

// named puts the paths of the caller in a message that names the copies.
func (s *sidecars) named(err error) error {
	var wrong *InvalidError
	if errors.As(err, &wrong) {
		wrong.Detail = strings.NewReplacer(s.names...).Replace(wrong.Detail)
	}
	return err
}

func (s *sidecars) close() {
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

// add checks a file of chapters, tags, or timestamps, and gives the path of its copy.
func (s *sidecars) add(path, hint string) (string, error) {
	if err := checkInput(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, sidecarLimit+1))
	_ = f.Close()
	if err != nil {
		return "", err
	}
	if len(data) > sidecarLimit {
		return "", invalid(hint, "the file is larger than 32 MiB")
	}
	if err := checkXML(data, path, hint); err != nil {
		return "", err
	}
	if s.dir == "" {
		if s.dir, err = os.MkdirTemp("", "ncly-mkvtoolnix-"); err != nil {
			return "", err
		}
	}
	entry, err := os.CreateTemp(s.dir, "*"+filepath.Ext(path))
	if err != nil {
		return "", err
	}
	s.names = append(s.names, entry.Name(), path)
	_, err = entry.Write(data)
	return entry.Name(), errors.Join(err, entry.Close())
}

// checkXML refuses an XML file that names another file. Any other text passes.
func checkXML(data []byte, path, hint string) error {
	start := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n")
	// UTF-16 and UTF-32 hold a zero byte, and no reader here checks them.
	if bytes.IndexByte(start, 0) >= 0 {
		return invalid(hint, "the file is not UTF-8 text")
	}
	if !bytes.HasPrefix(start, []byte("<")) {
		// mkvmerge also reads XML after other bytes, which no reader here accepts.
		if bytesInText.Match(start) {
			return invalid(hint, "the XML does not start with <")
		}
		return nil
	}
	decoder := xml.NewDecoder(bytes.NewReader(start))
	decoder.CharsetReader = func(name string, r io.Reader) (io.Reader, error) {
		encoding, err := htmlindex.Get(name)
		if err != nil {
			return nil, err
		}
		return encoding.NewDecoder().Reader(r), nil
	}
	var open []string
	text := map[int]string{}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return invalid(hint, "%s", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			open = append(open, t.Name.Local)
			text[len(open)] = ""
		case xml.CharData:
			text[len(open)] += string(t)
		case xml.EndElement:
			if binaryElements[t.Name.Local] && strings.HasPrefix(strings.TrimSpace(text[len(open)]), "@") {
				return refused(CodeFileReference, "file-reference", path, "%s", t.Name.Local)
			}
			open = open[:len(open)-1]
		}
	}
}
