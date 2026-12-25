package client

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// marks holds what only some formats show.
type marks struct {
	paths, groups int
	gray          float64
}

// parseSVG reads an SVG file whole, and checks the color of each path.
func (l layout) parseSVG(raw []byte) (page, marks, error) {
	var p page
	var m marks
	bad := errors.New("malformed SVG file")
	d := xml.NewDecoder(bytes.NewReader(raw))
	elements, inherited, empty := 0, "", false
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return p, m, err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		attr := map[string]string{}
		for _, a := range start.Attr {
			attr[a.Name.Local] = a.Value
		}
		elements++
		switch name := start.Name.Local; {
		case elements == 1:
			w, wide := strings.CutSuffix(attr["width"], "pt")
			h, high := strings.CutSuffix(attr["height"], "pt")
			var errW, errH error
			p.width, errW = strconv.ParseFloat(w, 64)
			p.height, errH = strconv.ParseFloat(h, 64)
			if name != "svg" || !wide || !high || errW != nil || errH != nil {
				return p, m, bad
			}
		case name == "g" && inherited == "":
			inherited = attr["fill"]
			if inherited != l.color {
				return p, m, bad
			}
		case name == "g":
			m.groups++
		case name == "path":
			m.paths++
			data, given := attr["d"]
			shapes := strings.Count(data, "M") + strings.Count(data, "m")
			empty = empty || data == ""
			if !given || shapes == 0 && data != "" || strings.Count(data, "z") != shapes {
				return p, m, bad
			}
			if fill := attr["fill"]; l.fill != "" && fill != l.color && fill != l.fill {
				return p, m, bad
			}
			p.shapes += shapes
		}
	}
	// Only --flat and a GIMP path write an empty path, alone and for a drawing without shapes.
	if empty && (!l.Flat && l.backend != "gimppath" || m.paths != 1 || p.shapes != 0) {
		return p, m, bad
	}
	if inherited == "" || !bytes.HasSuffix(raw, []byte("</svg>\n")) {
		return p, m, bad
	}
	return p, m, nil
}

// parseDXF reads the pairs of group codes and values of a DXF file.
func parseDXF(raw []byte) (page, error) {
	var p page
	bad := errors.New("malformed DXF file")
	lines := strings.Split(string(raw), "\n")
	if len(lines)%2 != 1 || lines[len(lines)-1] != "" || !bytes.HasSuffix(raw, []byte("\n  0\nENDSEC\n  0\nEOF\n")) {
		return p, bad
	}
	ends, corner := 0, false
	for i := 0; i+1 < len(lines); i += 2 {
		code, value := strings.TrimSpace(lines[i]), lines[i+1]
		if _, err := strconv.Atoi(code); err != nil {
			return p, bad
		}
		var err error
		switch {
		case code == "9":
			corner = value == "$EXTMAX"
		case corner && code == "10":
			p.width, err = strconv.ParseFloat(value, 64)
		case corner && code == "20":
			p.height, err = strconv.ParseFloat(value, 64)
		case code == "0":
			corner = false
			switch value {
			case "POLYLINE":
				p.shapes++
			case "SEQEND":
				ends++
			}
		}
		if err != nil {
			return p, bad
		}
	}
	if ends != p.shapes {
		return p, bad
	}
	return p, nil
}

// parseGeoJSON counts the closed rings of the polygons. The format holds no image size.
func parseGeoJSON(raw []byte) (page, error) {
	var p page
	var doc struct {
		Type     string `json:"type"`
		Features []struct {
			Geometry struct {
				Type        string         `json:"type"`
				Coordinates [][][2]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return p, err
	}
	bad := errors.New("malformed GeoJSON file")
	if doc.Type != "FeatureCollection" || !bytes.HasSuffix(raw, []byte("}\n")) {
		return p, bad
	}
	for _, f := range doc.Features {
		if f.Geometry.Type != "Polygon" {
			return p, bad
		}
		for _, ring := range f.Geometry.Coordinates {
			if len(ring) < 2 || ring[0] != ring[len(ring)-1] {
				return p, bad
			}
			p.shapes++
		}
	}
	return p, nil
}

// parseXFig reads the header, then each spline with its points and factors.
func parseXFig(raw []byte, paper string) (page, error) {
	var p page
	bad := errors.New("malformed XFig file")
	lines := strings.Split(string(raw), "\n")
	start := slices.Index(lines, "1200 2")
	if len(lines) < 10 || lines[0] != "#FIG 3.2" || !strings.EqualFold(lines[5], paper) || start < 0 {
		return p, bad
	}
	i := start + 1
	for ; i < len(lines) && strings.HasPrefix(lines[i], "0 "); i++ {
	}
	if i >= len(lines) || !strings.HasPrefix(lines[i], "6 ") {
		return p, bad
	}
	for i++; i < len(lines) && strings.HasPrefix(lines[i], "3 "); {
		words := strings.Fields(lines[i])
		count, err := strconv.Atoi(words[len(words)-1])
		if len(words) != 14 || err != nil || count < 1 || count > len(raw) {
			return p, bad
		}
		// Two coordinates and one factor follow for each point, over any number of lines.
		values := 0
		for i++; i < len(lines) && values < 3*count; i++ {
			for word := range strings.FieldsSeq(lines[i]) {
				if _, err := strconv.ParseFloat(word, 64); err != nil {
					return p, bad
				}
				values++
			}
		}
		if values != 3*count {
			return p, bad
		}
		p.shapes++
	}
	if rest := lines[min(i, len(lines)):]; len(rest) != 2 || rest[0] != "-6" || rest[1] != "" {
		return p, bad
	}
	return p, nil
}

// parsePGM reads the size and every pixel of the image.
func parsePGM(raw []byte) (page, marks, error) {
	var width, height int
	bad := errors.New("malformed PGM file")
	parts := bytes.SplitN(raw, []byte("\n"), 4)
	if len(parts) != 4 || string(parts[0]) != "P5" || !bytes.HasPrefix(parts[1], []byte("#")) {
		return page{}, marks{}, bad
	}
	if _, err := fmt.Sscanf(string(parts[2]), "%d %d 255", &width, &height); err != nil {
		return page{}, marks{}, bad
	}
	if width < 1 || height < 1 || len(parts[3])/height != width || len(parts[3])%height != 0 {
		return page{}, marks{}, bad
	}
	sum := 0
	for _, b := range parts[3] {
		sum += int(b)
	}
	return page{width: float64(width), height: float64(height)}, marks{gray: float64(sum) / float64(len(parts[3]))}, nil
}
