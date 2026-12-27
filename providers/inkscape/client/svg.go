package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	svgSpace   = "http://www.w3.org/2000/svg"
	xlinkSpace = "http://www.w3.org/1999/xlink"
)

var editorSpaces = []string{"http://www.inkscape.org/namespaces/inkscape", "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"}

// Attributes whose value can hold a CSS url().
var paints = []string{"style", "fill", "stroke", "filter", "mask", "clip-path", "marker", "marker-start", "marker-mid", "marker-end", "cursor"}

// checkSVG reads an input before Inkscape can resolve its files or addresses: Inkscape replaces a lost one with a placeholder and exits 0.
func checkSVG(raw []byte) error { return checkNested(raw, 0) }

// element is an open element of a drawing. A switch counts what Inkscape can draw in it.
type element struct {
	name  string
	drawn int
	html  bool
}

func checkNested(raw []byte, depth int) error {
	stack := []*element{{}}
	var css strings.Builder
	return walk(raw, func(tok xml.Token) error {
		top := stack[len(stack)-1]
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
			if top.name == "style" {
				css.Write(t)
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			if top.name == "style" {
				defer css.Reset()
				return checkCSS(css.String())
			}
			if top.html && top.drawn == 0 {
				return refuse(Unsupported)
			}
		case xml.StartElement:
			name := t.Name.Local
			// Without its own size, Inkscape leaves an embedded drawing out.
			if depth > 0 && len(stack) == 1 && !sized(t) {
				return refuse(Broken)
			}
			switch strings.ToLower(name) {
			case "foreignobject":
				// A switch can hold a drawing for the programs that skip this element, as Inkscape does.
				if top.name != "switch" {
					return refuse(Unsupported)
				}
				top.html = true
			case "include", "video", "audio", "link":
				if t.Name.Space == "" || t.Name.Space == svgSpace || strings.EqualFold(name, "include") {
					return refuse(Unsupported)
				}
			default:
				if (t.Name.Space == "" || t.Name.Space == svgSpace) && !slices.Contains(undrawn, name) {
					top.drawn++
				}
			}
			stack = append(stack, &element{name: name})
			return checkAttributes(t, depth)
		}
		return nil
	})
}

// These elements draw nothing, so none of them replaces the HTML of a switch.
var undrawn = []string{"title", "desc", "metadata", "defs", "style", "script"}

// sized reports whether a root has a viewBox, or a width and a height that do not depend on a parent.
func sized(root xml.StartElement) bool {
	sides := 0
	for _, a := range root.Attr {
		if a.Name.Space != "" {
			continue
		}
		v := strings.TrimSpace(a.Value)
		switch a.Name.Local {
		case "viewBox":
			box := strings.Fields(strings.ReplaceAll(v, ",", " "))
			if len(box) == 4 && finite(box[0]) && finite(box[1]) && positive(box[2]) && positive(box[3]) {
				return true
			}
		case "width", "height":
			if length.MatchString(v) && !strings.HasSuffix(v, "%") && positive(strings.TrimRight(v, "ceimnptxQ")) {
				sides++
			}
		}
	}
	return sides == 2
}

func finite(v string) bool {
	n, err := strconv.ParseFloat(v, 64)
	return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func positive(v string) bool {
	n, err := strconv.ParseFloat(v, 64)
	return err == nil && n > 0 && !math.IsInf(n, 0)
}

func checkAttributes(t xml.StartElement, depth int) error {
	name := t.Name.Local
	embedded, absolute := false, false
	for _, a := range t.Attr {
		v := strings.TrimSpace(a.Value)
		local := strings.ToLower(a.Name.Local)
		switch {
		case local == "base":
			return refuse(External)
		case local == "absref":
			absolute = true
		case local == "href" && (a.Name.Space == "" || a.Name.Space == xlinkSpace):
			if err := checkLink(name, v, depth); err != nil {
				return err
			}
			embedded = embedded || strings.HasPrefix(v, "data:")
		case a.Name.Space != "":
		case slices.Contains(paints, local):
			if err := checkCSS(v); err != nil {
				return err
			}
		case !validLength(name, a.Name.Local, v):
			return refuse(Broken)
		}
	}
	// Inkscape reads this path when it cannot use the link.
	if absolute && !embedded {
		return refuse(External)
	}
	return nil
}

func checkLink(element, link string, depth int) error {
	inside := link == "" || strings.HasPrefix(link, "#")
	data := strings.HasPrefix(strings.ToLower(link), "data:")
	switch {
	case element == "a":
		return nil
	case element == "image" && inside:
		return refuse(Broken)
	case data && (element == "image" || element == "feImage"):
		return checkEmbedded(link, depth)
	case inside || data:
		return nil
	}
	return refuse(External)
}

// Inkscape leaves a text here as it is, because it is not drawn in place.
var templates = []string{"defs", "symbol", "pattern", "mask", "clipPath", "marker"}

func hidden(t xml.StartElement) bool {
	for _, a := range t.Attr {
		if a.Name.Local == "display" && a.Value == "none" || a.Name.Local == "style" && strings.Contains(strings.ReplaceAll(a.Value, " ", ""), "display:none") {
			return true
		}
	}
	return slices.Contains(templates, t.Name.Local)
}

var (
	cssCommentsAndStrings = regexp.MustCompile(`(?s)/\*.*?\*/|"[^"]*"|'[^']*'`)
	hideRule              = regexp.MustCompile(`(?i)[{;]\s*display\s*:\s*none\s*(?:!\s*important\s*)?[;}]`)
)

// checkResult reads a plain SVG that Inkscape wrote. It has no editor metadata, and an outline draws no text.
func checkResult(raw []byte, plain, outline bool) error {
	unseen, text, style := 0, 0, 0
	var css strings.Builder
	var remaining, rule bool
	err := walk(raw, func(tok xml.Token) error {
		switch t := tok.(type) {
		case xml.CharData:
			if outline && style > 0 {
				css.Write(t)
			}
			if outline && text > 0 && unseen == 0 && len(bytes.TrimSpace(t)) > 0 {
				remaining = true
			}
		case xml.EndElement:
			if style == 1 && css.Len() > 0 {
				rule = rule || hideRule.MatchString(cssCommentsAndStrings.ReplaceAllString(css.String(), " "))
				css.Reset()
			}
			unseen, text, style = max(unseen-1, 0), max(text-1, 0), max(style-1, 0)
		case xml.StartElement:
			if style > 0 || t.Name.Local == "style" {
				style++
			}
			if unseen > 0 || hidden(t) {
				unseen++
			}
			if text > 0 || t.Name.Local == "text" || t.Name.Local == "flowRoot" {
				text++
			}
			if plain && slices.Contains(editorSpaces, t.Name.Space) {
				return ErrResult
			}
			for _, a := range t.Attr {
				if plain && slices.Contains(editorSpaces, a.Name.Space) {
					return ErrResult
				}
			}
		}
		return nil
	})
	if outline && err != nil {
		return ErrResult
	}
	if !remaining {
		return err
	}
	// A stylesheet can follow the text it hides. Check the complete export first.
	if rule {
		return refuse(Unsupported)
	}
	return ErrResult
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
	case "rect", "circle", "ellipse", "line", "svg", "image":
	default:
		return true
	}
	if v == "auto" && (attr == "rx" || attr == "ry") {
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
