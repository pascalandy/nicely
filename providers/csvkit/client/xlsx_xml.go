package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"
)

func validZIPMemberName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, '\\') {
		return false
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return false
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func isInternalTargetMode(mode string) bool {
	return mode == "" || strings.EqualFold(mode, "Internal")
}

func resolveOOXMLTarget(baseDir, target string) (string, bool) {
	if target == "" || strings.ContainsRune(target, '\\') {
		return "", false
	}
	var raw string
	if strings.HasPrefix(target, "/") {
		raw = strings.TrimPrefix(target, "/")
	} else if baseDir == "" || baseDir == "." {
		raw = target
	} else {
		raw = baseDir + "/" + target
	}
	var parts []string
	for _, seg := range strings.Split(raw, "/") {
		switch seg {
		case "":
			return "", false
		case ".":
			continue
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

func isXMLSpace(data []byte) bool {
	for _, b := range data {
		if b != 0x20 && b != 0x09 && b != 0x0D && b != 0x0A {
			return false
		}
	}
	return true
}

func verifyStrictXML(data []byte) (xml.Name, error) {
	if len(data) == 0 || !utf8.Valid(data) {
		return xml.Name{}, fs.ErrInvalid
	}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	depth, roots := 0, 0
	var root xml.Name
	sawToken, sawDirective := false, false
	for {
		start := dec.InputOffset()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return xml.Name{}, fs.ErrInvalid
		}
		end := dec.InputOffset()
		switch t := tok.(type) {
		case xml.StartElement:
			seenAttrs := make(map[xml.Name]struct{}, len(t.Attr))
			for _, attr := range t.Attr {
				key := attr.Name
				if _, dup := seenAttrs[key]; dup {
					return xml.Name{}, fs.ErrInvalid
				}
				seenAttrs[key] = struct{}{}
			}
			if depth == 0 {
				roots++
				if roots > 1 {
					return xml.Name{}, fs.ErrInvalid
				}
				root = t.Name
			}
			depth++
			sawToken = true
		case xml.EndElement:
			if depth <= 0 {
				return xml.Name{}, fs.ErrInvalid
			}
			depth--
			sawToken = true
		case xml.CharData:
			if depth == 0 && (!isXMLSpace(t) || start < 0 || end < start || int(end) > len(body) || !isXMLSpace(body[start:end])) {
				return xml.Name{}, fs.ErrInvalid
			}
			if len(t) > 0 {
				sawToken = true
			}
		case xml.Directive:
			if depth != 0 || roots != 0 || sawDirective {
				return xml.Name{}, fs.ErrInvalid
			}
			sawDirective = true
			sawToken = true
		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") {
				if t.Target != "xml" || sawToken || depth != 0 || roots != 0 {
					return xml.Name{}, fs.ErrInvalid
				}
			}
			sawToken = true
		case xml.Comment:
			sawToken = true
		default:
			return xml.Name{}, fs.ErrInvalid
		}
	}
	if roots != 1 || depth != 0 {
		return xml.Name{}, fs.ErrInvalid
	}
	return root, nil
}
