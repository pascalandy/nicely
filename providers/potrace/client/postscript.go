package client

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
)

var errPostScript = errors.New("malformed PostScript file")

const (
	filterStart = "currentfile /ASCII85Decode filter /"
	filterEnd   = "Decode filter cvx exec"
)

// parsePostScript decodes a potrace EPS or PostScript file, and counts the shapes of each page.
func parsePostScript(raw []byte, eps bool, compression string) ([]page, error) {
	first, box := "%!PS-Adobe-3.0\n", "%%BoundingBox: 0 0 "
	if eps {
		first, box = "%!PS-Adobe-3.0 EPSF-3.0\n", "%%HiResBoundingBox: 0 0 "
	}
	if !bytes.HasPrefix(raw, []byte(first)) || !bytes.HasSuffix(raw, []byte("\n%%EOF\n")) {
		return nil, errPostScript
	}
	want := map[string]string{"": "LZW", "level2": "LZW", "level3": "Flate"}[compression]
	var width, height float64
	var pages []page
	prologue, total := true, -1
	for len(raw) > 0 {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		if name, found := bytes.CutPrefix(line, []byte(filterStart)); found {
			data, after, closed := bytes.Cut(rest, []byte("~>\n"))
			if !closed || string(name) != want+filterEnd {
				return nil, errPostScript
			}
			text, err := decodeFilter(data, want)
			if err != nil {
				return nil, err
			}
			raw = append(append(text, '\n'), after...)
			continue
		}
		switch words := bytes.Fields(line); {
		case bytes.HasPrefix(line, []byte(box)):
			if _, err := fmt.Sscanf(string(line[len(box):]), "%f %f", &width, &height); err != nil {
				return nil, errPostScript
			}
		case bytes.HasPrefix(line, []byte("%%Page: ")):
			if string(line) != fmt.Sprintf("%%%%Page: %d %d", len(pages)+1, len(pages)+1) {
				return nil, errPostScript
			}
			prologue, pages = false, append(pages, page{width: width, height: height})
		case bytes.HasPrefix(line, []byte("%%Pages: ")) && string(line) != "%%Pages: (atend)":
			if _, err := fmt.Sscanf(string(line), "%%%%Pages: %d", &total); err != nil {
				return nil, errPostScript
			}
		case !prologue && len(words) > 0:
			// z, b, and w each close one shape.
			if last := words[len(words)-1]; len(last) == 1 && bytes.Contains([]byte("zbw"), last) {
				pages[len(pages)-1].shapes++
			}
		}
	}
	if total != len(pages) {
		return nil, errPostScript
	}
	return pages, nil
}

func decodeFilter(data []byte, filter string) ([]byte, error) {
	packed, err := io.ReadAll(ascii85.NewDecoder(bytes.NewReader(data)))
	if err != nil {
		return nil, err
	}
	if filter == "LZW" {
		return decodeLZW(packed)
	}
	r, err := zlib.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// decodeLZW reads the PostScript LZW format, whose code width grows one code earlier than compress/lzw expects.
func decodeLZW(data []byte) ([]byte, error) {
	const reset, end = 256, 257
	var out, previous []byte
	var table [][]byte
	bits, held, width := uint32(0), 0, 9
	for _, b := range data {
		bits, held = bits<<8|uint32(b), held+8
		if held < width {
			continue
		}
		held -= width
		code := int(bits >> held & (1<<width - 1))
		switch code {
		case end:
			return out, nil
		case reset:
			table, previous, width = table[:0], nil, 9
			continue
		}
		var entry []byte
		switch index := code - 258; {
		case code < reset:
			entry = []byte{byte(code)}
		case index < len(table):
			entry = table[index]
		case index == len(table) && previous != nil:
			entry = append(bytes.Clone(previous), previous[0])
		default:
			return nil, errPostScript
		}
		out = append(out, entry...)
		if previous != nil && len(table) < 4096-258 {
			table = append(table, append(bytes.Clone(previous), entry[0]))
		}
		previous = entry
		for width < 12 && len(table)+258+1 >= 1<<width {
			width++
		}
	}
	return nil, errPostScript
}
