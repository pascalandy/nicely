package client

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	// FLAC, TIFF, and Matroska or WebM.
	for _, start := range []string{"fLaC", "II*\x00", "MM\x00*", "\x1a\x45\xdf\xa3"} {
		if bytes.HasPrefix(data, []byte(start)) {
			return true
		}
	}
	// MP4, M4A, MOV, HEIC, and AVIF name their brand after ftyp. An MP3 or AAC file without tags starts with a frame.
	return len(data) > 11 && string(data[4:8]) == "ftyp" ||
		len(data) > 1 && data[0] == 0xFF && bytes.IndexByte([]byte{0xFB, 0xFA, 0xF3, 0xF2, 0xE3, 0xE2, 0xF1, 0xF9}, data[1]) >= 0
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
