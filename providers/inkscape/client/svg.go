package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Box struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func parseBoxes(text string) ([]Box, error) {
	var boxes []Box
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		fields := strings.Split(line, ",")
		if len(fields) != 5 || fields[0] == "" {
			return nil, ErrResult
		}
		b := Box{ID: fields[0]}
		for i, p := range []*float64{&b.X, &b.Y, &b.Width, &b.Height} {
			n, err := strconv.ParseFloat(fields[i+1], 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || i >= 2 && n < 0 {
				return nil, ErrResult
			}
			*p = n
		}
		boxes = append(boxes, b)
	}
	return boxes, nil
}

var localURL = regexp.MustCompile(`(?i)url\(\s*['"]?#([a-z0-9_.:-]+)['"]?\s*\)`)

// Check decoded attributes before the editor can resolve files or URLs.
// Reject CSS escapes, external styles and alternate bases even on local fragments.
func checkSVG(raw []byte, input, outline bool) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	root := false
	ids := map[string]bool{}
	var refs []string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ErrDrawing
		}
		switch t := tok.(type) {
		case xml.Directive:
			return ErrDrawing
		case xml.ProcInst:
			if t.Target != "xml" {
				return ErrDrawing
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return ErrDrawing
			}
		case xml.EndElement:
			depth--
		case xml.StartElement:
			name := t.Name.Local
			if depth == 0 {
				if root || name != "svg" || t.Name.Space != "" && t.Name.Space != "http://www.w3.org/2000/svg" {
					return ErrDrawing
				}
				root = true
			}
			depth++
			if outline && (name == "text" || name == "flowRoot") {
				return ErrDrawing
			}
			if !input {
				continue
			}
			switch strings.ToLower(name) {
			case "script", "image", "feimage", "style", "foreignobject", "color-profile", "link", "include", "video", "audio":
				return ErrDrawing
			}
			seen := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if seen[a.Name] {
					return ErrDrawing
				}
				seen[a.Name] = true
				v := strings.TrimSpace(a.Value)
				if a.Name.Space == "" && !validLength(name, a.Name.Local, v) {
					return ErrDrawing
				}
				switch strings.ToLower(a.Name.Local) {
				case "base", "absref", "src":
					return ErrDrawing
				case "href":
					if !strings.HasPrefix(v, "#") {
						return ErrDrawing
					}
					refs = append(refs, v[1:])
				case "id":
					if ids[v] || v == "" {
						return ErrDrawing
					}
					ids[v] = true
				}
				for _, m := range localURL.FindAllStringSubmatch(v, -1) {
					refs = append(refs, m[1])
				}
				rest := strings.ToLower(localURL.ReplaceAllString(v, ""))
				if strings.Contains(rest, "url(") || strings.Contains(rest, "@import") || strings.Contains(rest, "/*") || strings.Contains(rest, "\\") {
					return ErrDrawing
				}
			}
		}
	}
	for _, id := range refs {
		if !ids[id] {
			return ErrDrawing
		}
	}
	if !root || depth != 0 {
		return ErrDrawing
	}
	return nil
}

// Inkscape silently omits shapes with an invalid length, even if other
// objects in the same drawing render successfully.
var length = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?(?:px|pt|pc|mm|cm|in|em|ex|Q|%)?$`)

func validLength(element, attr, v string) bool {
	switch element {
	case "rect", "circle", "ellipse", "line", "svg":
	default:
		return true
	}
	switch attr {
	case "width", "height", "r", "rx", "ry":
		return !strings.HasPrefix(v, "-") && length.MatchString(v)
	case "x", "y", "cx", "cy", "x1", "x2", "y1", "y2":
		return length.MatchString(v)
	}
	return true
}
