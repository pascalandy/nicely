package client

import (
	"encoding/hex"
	"strconv"
	"strings"
)

func parseLinearization(input string, show bool, raw rawResult, warnings []string) (LinearizationResult, error) {
	text := string(raw.stdout)
	result := LinearizationResult{Warnings: warnings}
	if _, ok := strings.CutPrefix(text, input+" is not linearized\n"); ok {
		return result, nil
	}
	if rest, ok := strings.CutPrefix(text, input+": no linearization errors\n"); ok {
		result.Linearized, result.Valid = true, true
		text = rest
	}
	if show {
		details, ok := strings.CutPrefix(text, input+": linearization data:\n")
		if ok {
			result.Linearized = true
			result.Details = strings.TrimSpace(details)
			return result, nil
		}
	} else if text == "" && (result.Valid || raw.exit == 3) {
		result.Linearized = true
		return result, nil
	}
	return LinearizationResult{}, malformed("linearization output")
}

const memoryUsagePrefix = "qpdf-max-memory-usage "

func parseMemoryUsage(stderr string) (int64, error) {
	for _, line := range textLines(stderr) {
		if value, ok := strings.CutPrefix(line, memoryUsagePrefix); ok {
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n <= 0 {
				return 0, malformed("memory usage")
			}
			return n, nil
		}
	}
	// qpdf only reports memory use on supported systems.
	return 0, nil
}

func (r *EncryptionResult) readLine(line string, showKey bool) error {
	name, value, _ := strings.Cut(line, ": ")
	switch name {
	case "stream encryption method", "string encryption method", "file encryption method":
		if value != "none" && value != "RC4" && value != "AESv2" && value != "AESv3" {
			return malformed("encryption method")
		}
		switch name {
		case "stream encryption method":
			r.StreamMethod = value
		case "string encryption method":
			r.StringMethod = value
		case "file encryption method":
			r.FileMethod = value
		}
	case "extract for accessibility", "extract for any purpose", "print low resolution", "print high resolution",
		"modify document assembly", "modify forms", "modify annotations", "modify other", "modify anything":
		if value != "allowed" && value != "not allowed" {
			return malformed("encryption permission")
		}
		r.Capabilities[name] = value == "allowed"
	default:
		if _, ok := strings.CutPrefix(line, "User password = "); ok || line == "User password =" {
			return nil
		}
		key, ok := strings.CutPrefix(line, "Encryption key = ")
		if !ok {
			return malformed("encryption output")
		}
		decoded, err := hex.DecodeString(key)
		if err != nil || len(decoded) < 5 || len(decoded) > 32 {
			return malformed("encryption key")
		}
		if showKey {
			r.EncryptionKey = key
		}
	}
	return nil
}

type PDFRef struct {
	Object     int `json:"object"`
	Generation int `json:"generation"`
}

type Page struct {
	Number   int
	Ref      PDFRef
	Contents []PDFRef
	Images   []PageImage
}

type PageImage struct {
	Name   string
	Ref    PDFRef
	Width  int
	Height int
}

type XrefEntry struct {
	Ref        PDFRef
	Compressed bool
	Offset     int64
	Stream     int
	Index      int
}

func parsePages(text string) ([]Page, error) {
	pages := []Page{}
	section := ""
	for _, line := range textLines(text) {
		switch line {
		case "content:", "images:":
			if len(pages) == 0 {
				return nil, malformed("pages output")
			}
			section = line
			continue
		}
		if numberAndRef, ok := strings.CutPrefix(line, "page "); ok {
			number, ref, _ := strings.Cut(numberAndRef, ": ")
			n, err := strconv.Atoi(number)
			object, ok := readRef(ref)
			if err != nil || n != len(pages)+1 || !ok {
				return nil, malformed("page header")
			}
			pages = append(pages, Page{Number: n, Ref: object})
			section = ""
			continue
		}
		if section == "" {
			return nil, malformed("pages output")
		}
		page := &pages[len(pages)-1]
		if section == "content:" {
			ref, ok := readRef(line)
			if !ok {
				return nil, malformed("page content reference")
			}
			page.Contents = append(page.Contents, ref)
			continue
		}
		image, ok := readImage(line)
		if !ok {
			return nil, malformed("page image reference")
		}
		page.Images = append(page.Images, image)
	}
	return pages, nil
}

func readRef(text string) (PDFRef, bool) {
	fields := strings.Fields(text)
	if len(fields) != 3 || fields[2] != "R" {
		return PDFRef{}, false
	}
	return parseRef(fields[0], fields[1])
}

func parseRef(object, generation string) (PDFRef, bool) {
	id, idErr := strconv.Atoi(object)
	gen, genErr := strconv.Atoi(generation)
	return PDFRef{Object: id, Generation: gen}, idErr == nil && genErr == nil && id > 0 && gen >= 0
}

func readImage(line string) (PageImage, bool) {
	sep := strings.LastIndex(line, ": ")
	if sep < 0 {
		return PageImage{}, false
	}
	refText, dims, _ := strings.Cut(line[sep+2:], ", ")
	width, height, _ := strings.Cut(dims, " x ")
	w, wErr := strconv.Atoi(width)
	h, hErr := strconv.Atoi(height)
	ref, ok := readRef(refText)
	return PageImage{Name: line[:sep], Ref: ref, Width: w, Height: h}, ok && wErr == nil && hErr == nil && w >= 0 && h >= 0
}

func parseXref(text string) ([]XrefEntry, error) {
	entries := []XrefEntry{}
	for _, line := range textLines(text) {
		before, after, _ := strings.Cut(line, ": ")
		object, generation, _ := strings.Cut(before, "/")
		ref, ok := parseRef(object, generation)
		if !ok {
			return nil, malformed("xref object reference")
		}
		entry := XrefEntry{Ref: ref}
		switch kind, data, _ := strings.Cut(after, "; "); kind {
		case "uncompressed":
			offset, _ := strings.CutPrefix(data, "offset = ")
			n, err := strconv.ParseInt(offset, 10, 64)
			if err != nil || n < 0 {
				return nil, malformed("xref offset")
			}
			entry.Offset = n
		case "compressed":
			stream, index, _ := strings.Cut(data, ", ")
			s, sOK := cutInt(stream, "stream = ")
			i, iOK := cutInt(index, "index = ")
			if !sOK || !iOK || s <= 0 || i < 0 {
				return nil, malformed("xref stream reference")
			}
			entry.Compressed, entry.Stream, entry.Index = true, s, i
		default:
			return nil, malformed("xref entry")
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return nil, malformed("xref output")
	}
	return entries, nil
}
