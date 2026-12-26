package client

import (
	"context"
	"encoding/xml"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Box is a page box in points, from its left bottom corner to its right top corner.
type Box struct {
	Name   string  `json:"name"`
	Left   float64 `json:"left"`
	Bottom float64 `json:"bottom"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
	// Inherited tells that the page takes the box from the page tree.
	Inherited bool `json:"inherited"`
}

// Page is the size and the rotation of one page.
type Page struct {
	Page   int   `json:"page"`
	Rotate int   `json:"rotate"`
	Boxes  []Box `json:"boxes"`
}

// ListPages reads the boxes of each page.
func (c Client) ListPages(ctx context.Context, call provider.Call, input, pages string) ([]Page, error) {
	s, d, err := c.reading(ctx, call, input, true)
	if err != nil {
		return nil, err
	}
	want, err := countPages(pages, d)
	if err != nil {
		return nil, err
	}
	ended, err := s.run(input, append([]string{"pages", fileArg(input)}, pageArgs(pages)...)...)
	if err != nil {
		return nil, err
	}
	// The first line repeats the file name. The rest is XML without a root.
	_, body, _ := strings.Cut(string(ended.Stdout), "\n<page ")
	var doc struct {
		Pages []struct {
			Number int `xml:"pagenum,attr"`
			Items  []struct {
				XMLName xml.Name
				L       float64 `xml:"l,attr"`
				B       float64 `xml:"b,attr"`
				R       float64 `xml:"r,attr"`
				T       float64 `xml:"t,attr"`
				V       float64 `xml:"v,attr"`
			} `xml:",any"`
		} `xml:"page"`
	}
	if err := xml.Unmarshal([]byte("<all><page "+body+"</all>"), &doc); err != nil || len(doc.Pages) != want {
		return nil, drifted("pages")
	}
	var list []Page
	for _, p := range doc.Pages {
		page := Page{Page: p.Number, Boxes: []Box{}}
		for _, item := range p.Items {
			switch name := item.XMLName.Local; {
			case name == "Rotate":
				page.Rotate = int(item.V)
			case strings.HasSuffix(name, "Box"):
				page.Boxes = append(page.Boxes, Box{name, item.L, item.B, item.R, item.T, false})
			}
		}
		list = append(list, page)
	}
	return s.inherit(input, list)
}

// inherit adds what the pages take from the page tree. Each page must have a box in the end.
func (s session) inherit(input string, list []Page) ([]Page, error) {
	var found []struct {
		Page   int
		Name   string
		Values []float64
	}
	if err := decode(input, s.ask("inherited.js", input, fileArg(input)), &found); err != nil {
		return nil, err
	}
	for i := range list {
		page := &list[i]
		for _, one := range found {
			switch v := one.Values; {
			case one.Page != page.Page:
			case one.Name == "Rotate" && len(v) == 1:
				page.Rotate = int(v[0])
			case len(v) == 4:
				page.Boxes = append(page.Boxes, Box{one.Name, min(v[0], v[2]), min(v[1], v[3]), max(v[0], v[2]), max(v[1], v[3]), true})
			default:
				return nil, drifted("run")
			}
		}
		if len(page.Boxes) == 0 {
			return nil, drifted("pages")
		}
	}
	return list, nil
}
