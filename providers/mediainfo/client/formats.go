package client

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
)

// format is one output of mediainfo. Its start and its end tell a whole output from another one or from a part.
// Root is the first element of an XML document.
type format struct{ option, start, end, root string }

// traceElements is the number of elements in a trace without any block: the root, the library, and the media.
const traceElements = 3

const xmlStart = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"

// reportFormats maps the values of --format to the names in sources/mediainfo-formats.txt.
// OLDXML stands only in sources/mediainfo-help.txt.
var reportFormats = map[string]format{
	"text":            {"", "General\n", "\n\n\n", ""},
	"html":            {"HTML", "<!DOCTYPE html>\n", "</html>\n\n", ""},
	"xml":             {"XML", xmlStart, ">\n\n", "MediaInfo"},
	"old-xml":         {"OLDXML", xmlStart, ">\n\n", "Mediainfo"},
	"json":            {"JSON", "{\n\"creatingLibrary\"", "}\n\n", ""},
	"csv":             {"CSV", "General\n", "\n\n\n", ""},
	"ebucore":         {"EBUCore_1.8_ps", xmlStart, ">\n\n", "ebuCoreMain"},
	"ebucore-json":    {"EBUCore_1.8_ps_JSON", "{\n\t\"ebucore:ebuCoreMain\"", "}\n\n", ""},
	"ebucore-1.6":     {"EBUCore_1.6", xmlStart, ">\n\n", "ebuCoreMain"},
	"ebucore-plus":    {"EBUCore+", "{\n  \"@context\"", "}\n\n", ""},
	"ebu-qc":          {"EBUQC", xmlStart, ">\n\n", "Report"},
	"fims":            {"FIMS_1.3", xmlStart, ">\n\n", "bmContent"},
	"mpeg-7":          {"MPEG-7_Strict", xmlStart, ">\n\n", "Mpeg7"},
	"mpeg-7-extended": {"MPEG-7_Extended", xmlStart, ">\n\n", "Mpeg7"},
	"pbcore":          {"PBCore_2.1", xmlStart, ">\n\n", "pbcoreInstantiationDocument"},
	"pbcore-2.0":      {"PBCore_2.0", xmlStart, ">\n\n", "pbcoreInstantiationDocument"},
	"pbcore-1.2":      {"PBCore_1.2", xmlStart, ">\n\n", "PBCoreDescriptionDocument"},
	"niso":            {"NISO_Z39.87", xmlStart, ">\n\n", "mix"},
}

var graphFormats = map[string]format{
	"svg": {"Graph_Svg", xmlStart, "</svg>\n\n", "svg"},
	"dot": {"Graph_Dot", "graph {\n", "}\n", ""},
}

var traceFormats = map[string]format{
	"text": {"", "0", "\n\n", ""},
	"xml":  {"XML", xmlStart, ">\n\n", "MediaTrace"},
}

func (f format) options() []string {
	if f.option == "" {
		return nil
	}
	return []string{"--Output=" + f.option}
}

// errEmpty reports a whole document that says nothing about the file.
var errEmpty = errors.New("empty document")

// verify reads a whole output, and checks its syntax when it is JSON or XML.
func (f format) verify(r io.Reader) error {
	ends := &endsWriter{}
	r = io.TeeReader(r, ends)
	var err error
	switch {
	case f.root != "":
		err = verifyXML(r, f.root)
	case strings.HasPrefix(f.start, "{"):
		err = verifyJSON(r)
	}
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return err
	}
	// A trace of a file without any block, such as a subtitle, is one empty line.
	if f.start == traceFormats["text"].start && string(ends.first) == "\n" {
		return errEmpty
	}
	if !bytes.HasPrefix(ends.first, []byte(f.start)) || !bytes.HasSuffix(ends.last, []byte(f.end)) {
		return errShape
	}
	return nil
}

// verifyXML asks for the root, and for an element inside it.
func verifyXML(r io.Reader, root string) error {
	d := xml.NewDecoder(r)
	elements := 0
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.Join(errShape, err)
		}
		if start, ok := token.(xml.StartElement); ok {
			if elements == 0 && start.Name.Local != root {
				return errShape
			}
			elements++
		}
	}
	if elements == 1 || root == "MediaTrace" && elements == traceElements {
		return errEmpty
	}
	return nil
}

func verifyJSON(r io.Reader) error {
	d := json.NewDecoder(r)
	depth := 0
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) && depth == 0 {
			return nil
		}
		if err != nil {
			return errors.Join(errShape, err)
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
}

// endsWriter keeps the first and the last bytes of what passes through it.
type endsWriter struct{ first, last []byte }

func (w *endsWriter) Write(p []byte) (int, error) {
	const size = 64
	if room := size - len(w.first); room > 0 {
		w.first = append(w.first, p[:min(room, len(p))]...)
	}
	w.last = append(w.last, p[max(0, len(p)-size):]...)
	w.last = slices.Clone(w.last[max(0, len(w.last)-size):])
	return len(p), nil
}
