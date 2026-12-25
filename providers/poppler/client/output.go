package client

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

var errShape = errors.New("pdftotext wrote a malformed output")

// Counts is what the checked output holds. Characters leaves white space out.
type Counts struct {
	Pages, Blocks, Lines, Words, Characters int
	// text is the plain text of the plain formats.
	text string
}

// inspect reads one whole UTF-8 output, and gives it back in the form that is safe to save.
func inspect(verb string, data []byte) ([]byte, Counts, error) {
	switch verb {
	case "html":
		return inspectHTML(clean(data))
	case "words", "blocks":
		data = bytes.ReplaceAll(clean(data), []byte("\f"), nil)
		counts, err := inspectXML(data)
		return data, counts, err
	case "table":
		counts, err := inspectTable(string(data))
		return data, counts, err
	}
	counts, err := inspectText(string(data))
	return data, counts, err
}

// clean removes what XML forbids. A form feed stays, because it ends each page of the HTML output.
func clean(data []byte) []byte {
	return bytes.Map(func(c rune) rune {
		if c < ' ' && !strings.ContainsRune("\t\n\r\f", c) || c == 0xfffe || c == 0xffff {
			return -1
		}
		return c
	}, bytes.ToValidUTF8(data, []byte("\ufffd")))
}

func (c *Counts) add(text string) {
	c.Words += len(strings.Fields(text))
	for _, r := range text {
		if !unicode.IsSpace(r) {
			c.Characters++
		}
	}
}

// inspectText relies on the form feed that ends each page.
func inspectText(text string) (Counts, error) {
	if !strings.HasSuffix(text, "\f") {
		return Counts{}, errShape
	}
	c := Counts{Pages: strings.Count(text, "\f"), text: text}
	c.add(text)
	for line := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\n' || r == '\f' }) {
		if strings.TrimSpace(line) != "" {
			c.Lines++
		}
	}
	return c, nil
}

// inspectHTML escapes the text, which -htmlmeta copies as it is, and names the charset.
func inspectHTML(data []byte) ([]byte, Counts, error) {
	const start, end = "<pre>\n", "</pre>\n</body>\n</html>\n"
	head, rest, found := strings.Cut(string(data), start)
	text, whole := strings.CutSuffix(rest, end)
	// The title or the author of a document can hold a form feed too.
	before, after, headed := strings.Cut(strings.ReplaceAll(head, "\f", ""), "<head>\n")
	if !found || !whole || !headed {
		return nil, Counts{}, errShape
	}
	counts, err := inspectText(text)
	page := before + "<head>\n<meta charset=\"utf-8\"/>\n" + after + start + html.EscapeString(text) + end
	return []byte(page), counts, err
}

func inspectXML(data []byte) (Counts, error) {
	var c Counts
	decoder := xml.NewDecoder(bytes.NewReader(data))
	inside := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			if c.Pages == 0 {
				return c, errShape
			}
			return c, nil
		}
		if err != nil {
			return c, errShape
		}
		switch part := token.(type) {
		case xml.StartElement:
			switch part.Name.Local {
			case "page":
				c.Pages++
			case "block":
				c.Blocks++
			case "line":
				c.Lines++
			case "word":
				inside = true
			}
		case xml.CharData:
			if inside {
				c.add(string(part))
			}
		case xml.EndElement:
			inside = false
		}
	}
}

const tableHead = "level\tpage_num\tpar_num\tblock_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n"

func inspectTable(text string) (Counts, error) {
	var c Counts
	rows, found := strings.CutPrefix(text, tableHead)
	if !found || !strings.HasSuffix(rows, "\n") {
		return c, errShape
	}
	for row := range strings.Lines(rows) {
		cells := strings.SplitN(strings.TrimSuffix(row, "\n"), "\t", 12)
		if len(cells) != 12 {
			return c, errShape
		}
		switch cells[0] {
		case "1":
			c.Pages++
		case "3":
			c.Blocks++
		case "4":
			c.Lines++
		case "5":
			c.add(cells[11])
		default:
			return c, errShape
		}
	}
	if c.Pages == 0 {
		return c, errShape
	}
	return c, nil
}

// same compares an output with the checked text. Latin1 and ASCII7 can change a character, so only their lines and pages count.
func same(encoding string, data []byte, want string) bool {
	switch encoding {
	case "UTF-8":
		return string(data) == want
	case "UTF-16":
		if len(data)%2 != 0 {
			return false
		}
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(data[2*i:])
		}
		return string(utf16.Decode(units)) == strings.ToValidUTF8(want, "\ufffd")
	}
	return len(data) > 0 && bytes.Count(data, []byte("\n")) == strings.Count(want, "\n") && bytes.Count(data, []byte("\f")) == strings.Count(want, "\f")
}

func unencoded(encoding, text string) (count int) {
	last, limited := map[string]rune{"Latin1": 0xff, "ASCII7": utf8.RuneSelf - 1}[encoding]
	for _, r := range text {
		if limited && r > last {
			count++
		}
	}
	return count
}
