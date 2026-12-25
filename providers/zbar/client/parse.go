package client

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bounds is the box around a code, in pixels from the top left corner of its page.
type Bounds struct{ X, Y, Width, Height int }

// Code is one decoded barcode or QR code.
type Code struct {
	Symbology   string
	Page        int
	Payload     []byte
	Orientation string
	Bounds      *Bounds
	// Guessed is true when zbarimg converted the payload from a charset that it guessed.
	Guessed bool
}

// Text returns the payload as text, and false when it is no printable UTF-8.
func (c Code) Text() (string, bool) {
	if !utf8.Valid(c.Payload) {
		return "", false
	}
	text := string(c.Payload)
	for _, r := range text {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			return "", false
		}
	}
	return text, true
}

type document struct {
	XMLName xml.Name `xml:"barcodes"`
	Sources []struct {
		Pages []struct {
			Num     int `xml:"num,attr"`
			Symbols []struct {
				Type        string `xml:"type,attr"`
				Orientation string `xml:"orientation,attr"`
				Polygon     struct {
					Points string `xml:"points,attr"`
				} `xml:"polygon"`
				Data *struct {
					Format string `xml:"format,attr"`
					Length int    `xml:"length,attr"`
					Text   string `xml:",chardata"`
				} `xml:"data"`
			} `xml:"symbol"`
		} `xml:"index"`
	} `xml:"source"`
}

// rawReturn stands for a carriage return, which an XML parser would turn into a newline.
// zbarimg writes any payload beyond ASCII as base64, so no payload holds this character.
const rawReturn = "\ue000"

func parseCodes(stdout []byte) ([]Code, error) {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.ReplaceAll(stdout, []byte("\r"), []byte(rawReturn))))
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}
	if rest, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if text, ok := rest.(xml.CharData); !ok || len(bytes.TrimSpace(text)) != 0 {
			return nil, fmt.Errorf("unexpected content after the XML")
		}
	}
	if len(doc.Sources) != 1 {
		return nil, fmt.Errorf("%d sources for one image", len(doc.Sources))
	}
	codes := []Code{}
	for _, page := range doc.Sources[0].Pages {
		for _, symbol := range page.Symbols {
			if symbol.Type == "" || symbol.Data == nil {
				return nil, fmt.Errorf("a symbol without a type or data")
			}
			code := Code{
				Symbology:   symbologyName(symbol.Type),
				Page:        page.Num + 1,
				Orientation: strings.ToLower(symbol.Orientation),
			}
			switch symbol.Data.Format {
			case "":
				code.Payload = []byte(strings.ReplaceAll(symbol.Data.Text, rawReturn, "\r"))
			case "base64":
				payload, err := base64.StdEncoding.DecodeString(strings.TrimSpace(symbol.Data.Text))
				if err != nil || len(payload) != symbol.Data.Length {
					return nil, fmt.Errorf("base64 data does not match its length")
				}
				code.Payload = payload
				code.Guessed = symbol.Type == "QR-Code" && bytes.ContainsFunc(payload, func(r rune) bool { return r > unicode.MaxASCII })
			default:
				return nil, fmt.Errorf("unknown data format")
			}
			bounds, err := parseBounds(symbol.Polygon.Points)
			if err != nil {
				return nil, err
			}
			code.Bounds = bounds
			codes = append(codes, code)
		}
	}
	return codes, nil
}

func parseBounds(points string) (*Bounds, error) {
	var box *Bounds
	var right, bottom int
	for point := range strings.FieldsSeq(points) {
		left, top, ok := strings.Cut(point, ",")
		x, errX := strconv.Atoi(left)
		y, errY := strconv.Atoi(top)
		if !ok || errX != nil || errY != nil {
			return nil, fmt.Errorf("malformed polygon point")
		}
		if box == nil {
			box, right, bottom = &Bounds{X: x, Y: y}, x, y
		}
		box.X, box.Y = min(box.X, x), min(box.Y, y)
		right, bottom = max(right, x), max(bottom, y)
	}
	if box != nil {
		box.Width, box.Height = right-box.X, bottom-box.Y
	}
	return box, nil
}
