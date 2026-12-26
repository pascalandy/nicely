package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
)

const (
	svgSpace   = "http://www.w3.org/2000/svg"
	xlinkSpace = "http://www.w3.org/1999/xlink"
)

var editorSpaces = []string{"http://www.inkscape.org/namespaces/inkscape", "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"}

// Attributes whose value can hold a CSS url().
var paints = []string{"style", "fill", "stroke", "filter", "mask", "clip-path", "marker", "marker-start", "marker-mid", "marker-end", "cursor"}

var embeddedURL = regexp.MustCompile(`(?i)url\(\s*(?:"\s*(?:#|data:)[^"]*"|'\s*(?:#|data:)[^']*'|(?:#|data:)[^)'"]*)\s*\)`)

// checkCSS refuses a style that names a file or an address. An escape could hide one.
func checkCSS(text string) error {
	rest := strings.ToLower(embeddedURL.ReplaceAllString(text, ""))
	if strings.Contains(rest, "url(") || strings.Contains(rest, "@import") {
		return refuse(External)
	}
	if strings.Contains(rest, "\\") {
		return refuse(Unsupported)
	}
	return nil
}

// checkSVG reads an input before Inkscape can resolve its files or addresses: Inkscape replaces a lost one with a placeholder and exits 0.
func checkSVG(raw []byte) error { return checkNested(raw, 0) }

func checkNested(raw []byte, depth int) error {
	var stack []string
	var css strings.Builder
	return walk(raw, func(tok xml.Token) error {
		switch t := tok.(type) {
		case xml.Directive:
			if bytes.Contains(t, []byte("<!ENTITY")) {
				return refuse(Unsupported)
			}
		case xml.ProcInst:
			if t.Target == "xml-stylesheet" {
				return refuse(External)
			}
		case xml.CharData:
			if len(stack) > 0 && stack[len(stack)-1] == "style" {
				css.Write(t)
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			if t.Name.Local == "style" {
				defer css.Reset()
				return checkCSS(css.String())
			}
		case xml.StartElement:
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			stack = append(stack, t.Name.Local)
			return checkElement(t, parent, depth)
		}
		return nil
	})
}

func checkElement(t xml.StartElement, parent string, depth int) error {
	name := t.Name.Local
	switch strings.ToLower(name) {
	case "foreignobject":
		// A switch has a drawing for the programs that skip this element, as Inkscape does.
		if parent != "switch" {
			return refuse(Unsupported)
		}
	case "include", "video", "audio", "link":
		return refuse(Unsupported)
	}
	linked, absolute := false, false
	for _, a := range t.Attr {
		v := strings.TrimSpace(a.Value)
		local := strings.ToLower(a.Name.Local)
		switch {
		case local == "base":
			return refuse(External)
		case local == "absref":
			absolute = true
		case local == "href" && (a.Name.Space == "" || a.Name.Space == xlinkSpace):
			linked = true
			embedded := strings.HasPrefix(strings.ToLower(v), "data:")
			if name != "a" && v != "" && !strings.HasPrefix(v, "#") && !embedded {
				return refuse(External)
			}
			if embedded && slices.Contains([]string{"image", "feImage"}, name) {
				if err := checkEmbedded(v, depth); err != nil {
					return err
				}
			}
		case a.Name.Space != "":
		case slices.Contains(paints, local):
			if err := checkCSS(v); err != nil {
				return err
			}
		case !validLength(name, a.Name.Local, v):
			return refuse(Broken)
		}
	}
	if absolute && !linked {
		return refuse(External)
	}
	return nil
}

// checkResult reads an SVG that Inkscape wrote. A plain SVG has no editor metadata, and an outline has no text.
func checkResult(raw []byte, plain, outline bool) error {
	return walk(raw, func(tok xml.Token) error {
		t, ok := tok.(xml.StartElement)
		if !ok {
			return nil
		}
		if outline && (t.Name.Local == "text" || t.Name.Local == "flowRoot") {
			return ErrResult
		}
		if plain && slices.Contains(editorSpaces, t.Name.Space) {
			return ErrResult
		}
		for _, a := range t.Attr {
			if plain && slices.Contains(editorSpaces, a.Name.Space) {
				return ErrResult
			}
		}
		return nil
	})
}

// walk gives each token of one complete svg document.
func walk(raw []byte, visit func(xml.Token) error) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	depth, root := 0, false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return refuse(Broken)
		}
		switch t := tok.(type) {
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return refuse(Broken)
			}
		case xml.EndElement:
			depth--
		case xml.StartElement:
			if depth == 0 {
				if root || t.Name.Local != "svg" || t.Name.Space != "" && t.Name.Space != svgSpace {
					return refuse(Broken)
				}
				root = true
			}
			depth++
		}
		if err := visit(tok); err != nil {
			return err
		}
	}
	if !root {
		return refuse(Broken)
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
