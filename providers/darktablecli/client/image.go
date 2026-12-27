package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var errImage = errors.New("incomplete or unexpected image")

func format(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "png"
	case ".jpg", ".jpeg":
		return "jpeg"
	}
	return ""
}

func decode(raw []byte, want string) (image.Point, error) {
	r := bytes.NewReader(raw)
	img, kind, err := image.Decode(r)
	if err != nil || kind != want || r.Len() != 0 {
		return image.Point{}, errImage
	}
	return img.Bounds().Size(), nil
}

type edit struct {
	Number    string `xml:"http://darktable.sf.net/ num,attr"`
	Operation string `xml:"http://darktable.sf.net/ operation,attr"`
	Enabled   string `xml:"http://darktable.sf.net/ enabled,attr"`
	Version   string `xml:"http://darktable.sf.net/ modversion,attr"`
	Params    string `xml:"http://darktable.sf.net/ params,attr"`
	Blend     string `xml:"http://darktable.sf.net/ blendop_params,attr"`
}

type description struct {
	Version string `xml:"http://darktable.sf.net/ xmp_version,attr"`
	End     int    `xml:"http://darktable.sf.net/ history_end,attr"`
	Entries []edit `xml:"history>Seq>li"`
}

// A broken sidecar can yield exit zero and an empty history stack.
func history(raw []byte) ([]edit, error) {
	var doc struct {
		XMLName     xml.Name    `xml:"adobe:ns:meta/ xmpmeta"`
		Description description `xml:"RDF>Description"`
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&doc); err != nil {
		return nil, errImage
	}
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errImage
		}
		switch v := t.(type) {
		case xml.ProcInst, xml.Comment:
		case xml.CharData:
			if len(bytes.TrimSpace(v)) != 0 {
				return nil, errImage
			}
		default:
			return nil, errImage
		}
	}
	d := doc.Description
	if d.Version != "5" || d.End <= 0 || d.End > len(d.Entries) {
		return nil, errImage
	}
	for i, e := range d.Entries {
		if e.Number != strconv.Itoa(i) || e.Operation == "" || e.Version == "" || e.Params == "" || (e.Enabled != "1" && e.Enabled != "0") {
			return nil, errImage
		}
	}
	return d.Entries[:d.End], nil
}

func matchesHistory(raw []byte, expected []edit) bool {
	start := bytes.Index(raw, []byte("<x:xmpmeta"))
	end := []byte("</x:xmpmeta>")
	stop := bytes.Index(raw, end)
	if start < 0 || stop < start {
		return false
	}
	got, err := history(raw[start : stop+len(end)])
	return err == nil && slices.Equal(got, expected)
}

func (r *Request) verify(reader io.Reader) error {
	raw, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	kind := format(r.Output)
	size, err := decode(raw, kind)
	if err != nil || size.X > r.Width || size.Y > r.Height {
		return errImage
	}
	if len(r.edits) > 0 && !matchesHistory(raw, r.edits) {
		return errImage
	}
	profile := "sRGB"
	if r.Adobe {
		profile = "Adobe RGB (compatible)"
	}
	if !hasProfile(raw, kind, profile) {
		return errImage
	}
	r.Size = size
	return nil
}
