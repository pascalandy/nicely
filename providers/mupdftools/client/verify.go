package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/pdf"
)

var errFormat = errors.New("the result has another format or is incomplete")

// verifyEnds accepts data between a known start and a known end.
func verifyEnds(start, end string) func([]byte) error {
	return func(data []byte) error {
		if !bytes.HasPrefix(data, []byte(start)) || !bytes.HasSuffix(bytes.TrimRight(data, " \r\n"), []byte(end)) {
			return errFormat
		}
		return nil
	}
}

// verifyPDF uses the shared check. loosePDF replaces it for the shapes that this check refuses.
var verifyPDF = pdf.Verify

// loosePDF fits a PDF with object streams, encryption, or an incremental update, which the shared check refuses.
// The reopen of the run has already read its pages.
var loosePDF = verifyEnds("%PDF-", "%%EOF")

// verifyFor returns the loose check for an encrypted input, because mutool keeps its encryption.
func verifyFor(encrypted *bool) func([]byte) error {
	return func(data []byte) error {
		if *encrypted {
			return loosePDF(data)
		}
		return verifyPDF(data)
	}
}

func verifyPNG(data []byte) error {
	if !bytes.HasSuffix(data, []byte("IEND\xaeB`\x82")) {
		return errFormat
	}
	_, err := png.Decode(bytes.NewReader(data))
	return err
}

// verifyNetpbm compares the length of the samples with the size in the header.
func verifyNetpbm(data []byte) error {
	var w, h, depth, limit, size int
	var body []byte
	switch {
	case bytes.HasPrefix(data, []byte("P7\n")):
		head, rest, ok := bytes.Cut(data, []byte("ENDHDR\n"))
		if _, err := fmt.Sscanf(string(head), "P7\nWIDTH %d\nHEIGHT %d\nDEPTH %d\nMAXVAL %d", &w, &h, &depth, &limit); !ok || err != nil {
			return errFormat
		}
		body, size = rest, w*h*depth
	case bytes.HasPrefix(data, []byte("P4\n")):
		if _, err := fmt.Sscanf(string(data[:min(len(data), 40)]), "P4\n%d %d\n", &w, &h); err != nil {
			return errFormat
		}
		body, size = data[len(fmt.Sprintf("P4\n%d %d\n", w, h)):], (w+7)/8*h
	case bytes.HasPrefix(data, []byte("P5\n")), bytes.HasPrefix(data, []byte("P6\n")):
		if _, err := fmt.Sscanf(string(data[3:min(len(data), 40)]), "%d %d\n%d\n", &w, &h, &limit); err != nil {
			return errFormat
		}
		depth = 1
		if data[1] == '6' {
			depth = 3
		}
		body, size = data[3+len(fmt.Sprintf("%d %d\n%d\n", w, h, limit)):], w*h*depth
	default:
		return errFormat
	}
	if size < 1 || len(body) != size {
		return errFormat
	}
	return nil
}

func verifyXML(data []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = true
	elements := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			if elements == 0 {
				return errFormat
			}
			return nil
		}
		if err != nil {
			return err
		}
		if _, ok := token.(xml.StartElement); ok {
			elements++
		}
	}
}

func verifyJSON(data []byte) error {
	var value struct{ Pages []json.RawMessage }
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if len(value.Pages) == 0 {
		return errFormat
	}
	return nil
}

// verifyText refuses a result without text, such as the text of a scanned page.
func verifyText(data []byte) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return &Error{CodeEmptyOutput, "text"}
	}
	if !utf8.Valid(data) {
		return errFormat
	}
	return nil
}

func verifyCBZ(pages *int) func([]byte) error {
	return func(data []byte) error {
		archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		if len(archive.File) != *pages {
			return errFormat
		}
		for _, f := range archive.File {
			r, err := f.Open()
			if err != nil {
				return err
			}
			page, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				return err
			}
			if err := verifyPNG(page); err != nil {
				return err
			}
		}
		return nil
	}
}

// verifyPWG walks each page of a PWG raster file: a header of 1796 bytes, then rows in runs of pixels.
func verifyPWG(pages *int) func([]byte) error {
	return func(data []byte) error {
		body, ok := bytes.CutPrefix(data, []byte("RaS2"))
		if !ok {
			return errFormat
		}
		found := 0
		for ; len(body) > 0; found++ {
			if len(body) < 1796 {
				return errFormat
			}
			field := func(at int) int { return int(binary.BigEndian.Uint32(body[at:])) }
			height, pixel, row := field(376), field(388)/8, field(392)
			if pixel < 1 || row < 1 {
				return errFormat
			}
			if body, ok = skipRows(body[1796:], height, pixel, row); !ok {
				return errFormat
			}
		}
		if found != *pages {
			return errFormat
		}
		return nil
	}
}

func skipRows(body []byte, height, pixel, row int) ([]byte, bool) {
	for height > 0 {
		if len(body) == 0 {
			return nil, false
		}
		height -= int(body[0]) + 1
		body = body[1:]
		for left := row; left > 0; {
			if len(body) == 0 {
				return nil, false
			}
			count, size := int(body[0])+1, pixel
			if body[0] > 128 {
				count = 257 - int(body[0])
				size = count * pixel
			}
			if left -= count * pixel; left < 0 || len(body) < 1+size {
				return nil, false
			}
			body = body[1+size:]
		}
	}
	return body, height == 0
}
