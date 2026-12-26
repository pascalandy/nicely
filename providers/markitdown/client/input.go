package client

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Format is a kind of input that the provider lets markitdown convert.
type Format string

const (
	FormatPDF  Format = "pdf"
	FormatDOCX Format = "docx"
	FormatPPTX Format = "pptx"
	FormatXLSX Format = "xlsx"
	FormatXLS  Format = "xls"
	FormatCSV  Format = "csv"
	FormatHTML Format = "html"
	FormatEPUB Format = "epub"
	FormatMSG  Format = "msg"
	FormatJSON Format = "json"
	FormatXML  Format = "xml"
	FormatZIP  Format = "zip"
	FormatText Format = "text"

	// formatLocked is an Office document behind a password.
	formatLocked Format = "locked"
	// inputLimit is the one of markitdown for a PDF. The provider keeps it for every input.
	inputLimit = 128 << 20
)

var fileFormats = map[string]Format{
	".pdf": FormatPDF, ".docx": FormatDOCX, ".pptx": FormatPPTX, ".xlsx": FormatXLSX, ".xls": FormatXLS,
	".csv": FormatCSV, ".html": FormatHTML, ".htm": FormatHTML, ".epub": FormatEPUB, ".msg": FormatMSG,
	".json": FormatJSON, ".xml": FormatXML, ".zip": FormatZIP,
}

var textSuffixes = []string{".txt", ".text", ".md", ".markdown"}

var mimeFormats = map[string]Format{
	"application/pdf": FormatPDF, "text/csv": FormatCSV, "application/csv": FormatCSV,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   FormatDOCX,
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": FormatPPTX,
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         FormatXLSX,
	"application/vnd.ms-excel": FormatXLS, "application/vnd.ms-outlook": FormatMSG,
	"text/html": FormatHTML, "application/xhtml+xml": FormatHTML, "application/epub+zip": FormatEPUB,
	"application/json": FormatJSON, "text/xml": FormatXML, "application/xml": FormatXML,
	"application/zip": FormatZIP, "text/plain": FormatText, "text/markdown": FormatText,
}

func (f Format) isText() bool {
	return slices.Contains([]Format{FormatCSV, FormatHTML, FormatJSON, FormatXML, FormatText}, f)
}

// isURI reports a name that markitdown would fetch or decode instead of opening a file.
func isURI(name string) bool {
	plain := strings.ToLower(strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, name))
	return slices.ContainsFunc([]string{"http:", "https:", "file:", "data:"}, func(scheme string) bool {
		return strings.HasPrefix(plain, scheme)
	})
}

func fileError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &SubjectError{Code: CodeFileNotFound, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	}
	return &UsageError{HintKey: "input", Value: path}
}

func readInput(path, subject string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, fileError(subject, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fileError(subject, err)
	}
	defer func() { _ = f.Close() }()
	return readAll(f, subject)
}

func readAll(r io.Reader, subject string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, inputLimit+1))
	switch {
	case err != nil:
		return nil, &RuntimeError{Err: err}
	case len(data) > inputLimit:
		return nil, &SubjectError{Code: CodeLimitExceeded, Subject: subject}
	case len(data) == 0:
		return nil, &SubjectError{Code: CodeInvalidInput, Subject: subject}
	}
	return data, nil
}

// isMedia reports an image, a sound, or a video from its first bytes, whatever its name says.
func isMedia(data []byte) bool {
	kind := http.DetectContentType(data)
	for _, prefix := range []string{"image/", "audio/", "video/", "application/ogg"} {
		if strings.HasPrefix(kind, prefix) {
			return true
		}
	}
	// An MP3 file without tags starts with a frame.
	return bytes.HasPrefix(data, []byte("fLaC")) || len(data) > 1 && data[0] == 0xFF && bytes.IndexByte([]byte{0xFB, 0xFA, 0xF3, 0xF2, 0xE3, 0xE2}, data[1]) >= 0
}

// document is an input that passed the checks of its format.
type document struct {
	format Format
	// names holds the files of a ZIP.
	names []string
}

// fileFormat reads the format from the name of a file.
func fileFormat(path string) (Format, error) {
	suffix := strings.ToLower(filepath.Ext(path))
	if format, ok := fileFormats[suffix]; ok {
		return format, nil
	}
	if slices.Contains(mediaSuffixes, suffix) {
		return "", &SubjectError{Code: CodeMediaInput, Subject: path}
	}
	return "", &SubjectError{Code: CodeUnsupportedFormat, Subject: path}
}

// sniff finds the format of a stream without a hint.
func sniff(data []byte, subject string) (Format, error) {
	switch {
	case isMedia(data):
		return "", &SubjectError{Code: CodeMediaInput, Subject: subject}
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return FormatPDF, nil
	case bytes.HasPrefix(data, []byte("PK")):
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", &SubjectError{Code: CodeInvalidInput, Subject: subject}
		}
		return zipKind(z), nil
	case bytes.HasPrefix(data, oleMagic):
		if kind := oleKind(data); kind != "" {
			return kind, nil
		}
		return "", &SubjectError{Code: CodeUnsupportedFormat, Subject: subject}
	case bytes.IndexByte(data, 0) >= 0 && !hasWideMark(data):
		return "", &SubjectError{Code: CodeUnsupportedFormat, Subject: subject}
	}
	return FormatText, nil
}

func hasWideMark(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff"))
}

// inspect checks that the content fits the format, and that markitdown would not lose a part of it in silence.
func inspect(data []byte, format Format, charset, subject string) (document, error) {
	refuse := func(code contract.Code) (document, error) {
		return document{}, &SubjectError{Code: code, Subject: subject}
	}
	doc := document{format: format}
	if isMedia(data) {
		return refuse(CodeMediaInput)
	}
	if format == formatLocked {
		return refuse(CodeProtected)
	}
	if format.isText() {
		if !fitsText(data, format, charset) {
			return refuse(CodeInvalidInput)
		}
		return doc, nil
	}
	if format == FormatPDF {
		// A cut PDF can still open, with a part of its pages.
		if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) || !bytes.Contains(data[max(0, len(data)-1024):], []byte("%%EOF")) {
			return refuse(CodeInvalidInput)
		}
		return doc, nil
	}
	if bytes.HasPrefix(data, oleMagic) {
		switch kind := oleKind(data); {
		case kind == formatLocked:
			return refuse(CodeProtected)
		case kind != format || !oleWhole(data):
			return refuse(CodeInvalidInput)
		}
		return doc, nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || format != FormatZIP && zipKind(z) != format {
		return refuse(CodeInvalidInput)
	}
	if format == FormatZIP {
		var s scan
		media, scanErr := s.files(z, 1, true)
		if media != "" {
			return document{}, &SubjectError{Code: CodeMediaInput, Subject: media}
		}
		doc.names, err = s.names, scanErr
	} else {
		err = checkPackage(z, format)
	}
	switch {
	case errors.Is(err, errLimit):
		return refuse(CodeLimitExceeded)
	case errors.Is(err, errLocked):
		return refuse(CodeProtected)
	case err != nil:
		return refuse(CodeInvalidInput)
	}
	return doc, nil
}

func fitsText(data []byte, format Format, charset string) bool {
	wide := hasWideMark(data) || strings.HasPrefix(charset, "utf-16")
	if bytes.IndexByte(data, 0) >= 0 != wide || !fitsCharset(data, charset) {
		return false
	}
	switch format {
	case FormatJSON:
		return wide || json.Valid(bytes.TrimPrefix(data, []byte("\ufeff")))
	case FormatXML:
		return wide || wellFormed(data)
	}
	return true
}

// fitsCharset tells whether the text can be in the charset. markitdown falls back to a guess in silence when it is not.
func fitsCharset(data []byte, charset string) bool {
	switch charset {
	case "":
		return true
	case "utf-8":
		return utf8.Valid(data)
	case "ascii":
		return bytes.IndexFunc(data, func(r rune) bool { return r >= utf8.RuneSelf }) < 0
	}
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return false
	}
	text, err := enc.NewDecoder().Bytes(data)
	return err == nil && !bytes.ContainsRune(text, utf8.RuneError)
}

// charsetName returns the name that both Go and Python know, or nothing for an unknown charset.
func charsetName(name string) string {
	plain := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", "-")
	switch plain {
	case "ascii", "us-ascii":
		return "ascii"
	case "latin-1", "latin1", "iso-8859-1":
		return "latin1"
	}
	if number, ok := strings.CutPrefix(plain, "cp125"); ok {
		plain = "windows-125" + number
	}
	enc, err := htmlindex.Get(plain)
	if err != nil {
		return ""
	}
	canonical, err := htmlindex.Name(enc)
	if err != nil || canonical == "replacement" || canonical == "x-user-defined" {
		return ""
	}
	return canonical
}

// wellFormed reads the tags of an XML text to its end.
func wellFormed(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	// The tags of every charset without a wide mark are ASCII, so the other bytes do not matter here.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) {
		text, err := io.ReadAll(r)
		for i, b := range text {
			if b >= utf8.RuneSelf {
				text[i] = '?'
			}
		}
		return bytes.NewReader(text), err
	}
	elements := 0
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return elements > 0
		}
		if err != nil {
			// A document type can define its own entities, which this reader does not know.
			return strings.Contains(err.Error(), "invalid character entity") && bytes.Contains(data, []byte("<!DOCTYPE"))
		}
		if _, ok := token.(xml.StartElement); ok {
			elements++
		}
	}
}
