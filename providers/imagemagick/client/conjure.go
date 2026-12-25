package client

import (
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
)

type checks = map[string]func(string) bool

// elements holds the MSL operations that magick runs, as sources/magick-experiments.txt shows, with a check of each attribute.
// magick ignores a damaged geometry without a message, so the client refuses it before.
var elements = map[string]checks{
	"resize":    {"geometry": resizing},
	"scale":     {"geometry": resizing},
	"sample":    {"geometry": resizing},
	"crop":      {"geometry": cropping},
	"shave":     {"geometry": sides(boxForm, 1, maxSide)},
	"rotate":    {"degrees": number(-360, 360)},
	"border":    {"geometry": sides(boxForm, 1, maxSide), "fill": colorForm.MatchString},
	"blur":      {"radius": number(0, 100), "sigma": number(0.1, 100)},
	"sharpen":   {"radius": number(0, 100), "sigma": number(0.1, 100)},
	"gamma":     {"red": number(0.01, 100), "green": number(0.01, 100), "blue": number(0.01, 100)},
	"solarize":  {"threshold": number(0, 65_535)},
	"flip":      {},
	"flop":      {},
	"trim":      {},
	"normalize": {},
	"equalize":  {},
	"enhance":   {},
	"despeckle": {},
	"minify":    {},
	"magnify":   {},
	"negate":    {},
	"strip":     {},
	"modulate":  {"factor": modulating},
	"quantize":  {"colors": integer(1, 65_536)},
	"edge":      {"radius": number(0, 100)},
	"swirl":     {"degrees": number(-360, 360)},
	"charcoal":  {"radius": number(0, 100), "sigma": number(0.1, 100)},
}

// optional holds the attributes that an element can leave out.
var optional = map[string]bool{"fill": true}

// conjure reads the whole MSL script, then writes a new one that holds only what the client checked.
func conjure(r Request) (job, error) {
	text, err := readScript(r.Inputs[0])
	if err != nil {
		return job{}, err
	}
	var s script
	decoder := xml.NewDecoder(strings.NewReader(text))
	var open []string
	images, closed := 0, false
	for {
		token, err := decoder.Token()
		line, _ := decoder.InputPos()
		refuse := func(detail string) (job, error) { return job{}, &ScriptError{line, detail} }
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return refuse("the script is no valid XML")
		}
		switch t := token.(type) {
		case xml.Directive:
			return refuse("a script holds no document type")
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" {
				return refuse("a script holds no text")
			}
		case xml.EndElement:
			open = open[:len(open)-1]
			closed = len(open) == 0
			if t.Name.Local == "image" || t.Name.Local == "group" {
				s.lines = append(s.lines, []word{{text: "/" + t.Name.Local}})
			}
		case xml.StartElement:
			name, parent := t.Name.Local, ""
			if len(open) > 0 {
				parent = open[len(open)-1]
			}
			if closed || t.Name.Space != "" || !fits(name, parent) {
				return refuse("the element " + clip(name) + " does not belong here")
			}
			open = append(open, name)
			switch {
			case name == "image" || name == "group":
				images = 0
				if len(t.Attr) != 0 {
					return refuse("the element " + name + " takes no attribute")
				}
				s.lines = append(s.lines, []word{{text: name}})
				continue
			case name != "read" && images == 0 && parent == "image":
				return refuse("the first element of an image is read")
			case name == "read" && images > 0:
				return refuse("an image reads one file")
			}
			images++
			words, err := s.element(t, line)
			if err != nil {
				return job{}, err
			}
			s.lines = append(s.lines, words)
		}
	}
	return s.job(r.Inputs[0], "conjure", renderMSL)
}

// fits gives the shape of a script: one image, or a group of them. A write belongs to its image, never to the group.
func fits(name, parent string) bool {
	switch parent {
	case "":
		return name == "image" || name == "group"
	case "group":
		return name == "image"
	case "image":
		return name == "read" || name == "write" || elements[name] != nil
	}
	return false
}

func (s *script) element(t xml.StartElement, line int) ([]word, error) {
	name := t.Name.Local
	if name == "read" || name == "write" {
		if len(t.Attr) != 1 || t.Attr[0].Name.Local != "filename" || t.Attr[0].Value == "" {
			return nil, &ScriptError{line, "the element " + name + " takes one attribute, filename"}
		}
		if name == "read" {
			return []word{{text: name}, {text: "filename"}, s.input(t.Attr[0].Value)}, nil
		}
		out, err := s.output(t.Attr[0].Value, nil, line)
		return []word{{text: name}, {text: "filename"}, out}, err
	}
	words := []word{{text: name}}
	var given []string
	for _, a := range t.Attr {
		check := elements[name][a.Name.Local]
		if check == nil || !check(a.Value) || slices.Contains(given, a.Name.Local) {
			return nil, &ScriptError{line, "the element " + name + " has no valid value for " + clip(a.Name.Local)}
		}
		given = append(given, a.Name.Local)
		words = append(words, word{text: a.Name.Local}, word{text: a.Value})
	}
	for attribute := range elements[name] {
		if !optional[attribute] && !slices.Contains(given, attribute) {
			return nil, &ScriptError{line, "the element " + name + " needs " + attribute}
		}
	}
	return words, nil
}

func clip(name string) string {
	if len(name) > 40 {
		return "with this name"
	}
	return name
}

// renderMSL writes the checked words. No checked value and no private name needs more than these escapes.
func renderMSL(lines [][]string) string {
	escape := strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;", `"`, "&quot;")
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	for _, words := range lines {
		b.WriteString("<" + words[0])
		for i := 1; i+1 < len(words); i += 2 {
			b.WriteString(" " + words[i] + `="` + escape.Replace(words[i+1]) + `"`)
		}
		if !slices.Contains([]string{"image", "group", "/image", "/group"}, words[0]) {
			b.WriteString("/")
		}
		b.WriteString(">\n")
	}
	return b.String()
}
