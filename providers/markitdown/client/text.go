package client

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
)

func fitsText(data []byte, format Format, charset string) bool {
	if hasWideMark(data) || strings.HasPrefix(charset, "utf-16") {
		var whole bool
		if data, whole = narrow(data, charset); !whole {
			return false
		}
	} else if !fitsCharset(data, charset) {
		return false
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	switch format {
	case FormatJSON:
		return json.Valid(bytes.TrimPrefix(data, []byte("\ufeff")))
	case FormatXML:
		return wellFormed(data)
	}
	return true
}

// narrow writes a UTF-16 text in UTF-8. The mark at the start and the charset must agree, because markitdown follows the charset.
// It refuses a text with half a character.
func narrow(data []byte, charset string) ([]byte, bool) {
	order, name := unicode.LittleEndian, "utf-16le"
	if bytes.HasPrefix(data, []byte("\xfe\xff")) || !hasWideMark(data) && charset == "utf-16be" {
		order, name = unicode.BigEndian, "utf-16be"
	}
	// The plain name utf-16 needs the mark. Without a charset, there is a mark.
	if charset != "" && charset != name && (charset != "utf-16" || !hasWideMark(data)) {
		return nil, false
	}
	text, err := unicode.UTF16(order, unicode.UseBOM).NewDecoder().Bytes(data)
	return text, err == nil && len(data)%2 == 0 && !bytes.ContainsRune(text, utf8.RuneError)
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
	case "utf-16", "utf16":
		return "utf-16"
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
