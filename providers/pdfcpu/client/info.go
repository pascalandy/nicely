package client

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Info is what pdfcpu info --json says about one PDF.
type Info struct {
	Source      string            `json:"source"`
	Version     string            `json:"version"`
	Pages       int               `json:"pageCount"`
	Sizes       []Size            `json:"pageSizes"`
	Title       string            `json:"title"`
	Author      string            `json:"author"`
	Subject     string            `json:"subject"`
	Producer    string            `json:"producer"`
	Creator     string            `json:"creator"`
	Created     string            `json:"creationDate"`
	Modified    string            `json:"modificationDate"`
	Keywords    []string          `json:"keywords"`
	Properties  map[string]string `json:"properties"`
	Tagged      bool              `json:"tagged"`
	Linearized  bool              `json:"linearized"`
	Watermarked bool              `json:"watermarked"`
	Form        bool              `json:"form"`
	Signatures  bool              `json:"signatures"`
	Bookmarks   bool              `json:"bookmarks"`
	Encrypted   bool              `json:"encrypted"`
	Attachments []Attachment      `json:"attachments"`
	Unit        string            `json:"unit"`
}

// Size is the size of a page in points.
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Attachment is one embedded file.
type Attachment struct {
	Name        string `json:"FileName"`
	Description string `json:"Desc"`
}

// info reads several PDFs in one call.
func (c *Client) info(path string, auth []string, links ...string) ([]Info, error) {
	r, err := c.must(path, append(append([]string{"info", "--json"}, auth...), append([]string{"--"}, links...)...)...)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Infos []Info `json:"infos"`
	}
	if err := json.Unmarshal(r.stdout, &answer); err != nil || len(answer.Infos) != len(links) {
		return nil, broken("pdfcpu info")
	}
	for _, i := range answer.Infos {
		if i.Pages < 1 || i.Version == "" || i.Unit != "points" {
			return nil, broken("pdfcpu info")
		}
	}
	return answer.Infos, nil
}

// property finds a property, also one that a PDF keeps outside the custom ones, such as Title.
func (i Info) property(name string) (string, bool) {
	if value, ok := i.Properties[name]; ok {
		return value, true
	}
	value := map[string]string{"Title": i.Title, "Author": i.Author, "Subject": i.Subject, "Creator": i.Creator}[name]
	return value, value != ""
}

// Box is one page boundary: its lower left and upper right corners in points.
// Default means that the page does not define it.
type Box struct {
	Name    string     `json:"name"`
	Corners [4]float64 `json:"corners"`
	Default bool       `json:"default"`
}

// Page is one page with its rotation in degrees and its boundaries.
type Page struct {
	Page     int   `json:"page"`
	Rotation int   `json:"rotation"`
	Boxes    []Box `json:"boxes"`
}

func (p Page) box(name string) Box {
	for _, b := range p.Boxes {
		if b.Name == name {
			return b
		}
	}
	return Box{}
}

func (b Box) size() Size { return Size{b.Corners[2] - b.Corners[0], b.Corners[3] - b.Corners[1]} }

var (
	pageLine = regexp.MustCompile(`^Page (\d+): rot=([+-]\d+) `)
	boxLine  = regexp.MustCompile(`^ *(Media|Crop|Trim|Bleed|Art)Box \(points\) \((-?[\d.]+), (-?[\d.]+), (-?[\d.]+), (-?[\d.]+)\) .*?(\(default\))?$`)
)

// pages reads the text of pdfcpu boxes list.
func (c *Client) pages(d Doc) ([]Page, error) {
	if known, ok := c.boxes[d.link]; ok {
		return known, nil
	}
	r, err := c.must(d.Path, append(append([]string{"boxes", "list"}, d.auth...), "--", d.link)...)
	if err != nil {
		return nil, err
	}
	var pages []Page
	for _, line := range strings.Split(string(r.stdout), "\n") {
		if m := pageLine.FindStringSubmatch(line); m != nil {
			page, _ := strconv.Atoi(m[1])
			rotation, _ := strconv.Atoi(m[2])
			pages = append(pages, Page{Page: page, Rotation: ((rotation % 360) + 360) % 360})
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := boxLine.FindStringSubmatch(strings.TrimRight(line, " "))
		if m == nil || len(pages) == 0 {
			return nil, broken("pdfcpu boxes list")
		}
		b := Box{Name: strings.ToLower(m[1]), Default: m[6] != ""}
		for i := range b.Corners {
			if b.Corners[i], err = strconv.ParseFloat(m[i+2], 64); err != nil {
				return nil, broken("pdfcpu boxes list")
			}
		}
		last := &pages[len(pages)-1]
		last.Boxes = append(last.Boxes, b)
	}
	if len(pages) != d.Info.Pages {
		return nil, broken("pdfcpu boxes list")
	}
	c.boxes[d.link] = pages
	return pages, nil
}

// Boxes lists the page boundaries of a PDF.
func (c *Client) Boxes(path string) ([]Page, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.pages(d)
}

// changed counts the pages whose rotation or boundaries differ.
func changed(before, after []Page) int {
	n := 0
	for i := range min(len(before), len(after)) {
		same := before[i].Rotation == after[i].Rotation && len(before[i].Boxes) == len(after[i].Boxes)
		for j := range before[i].Boxes {
			same = same && before[i].Boxes[j] == after[i].Boxes[j]
		}
		if !same {
			n++
		}
	}
	return n
}
