package client

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// isImage checks the end of a name, which pdfcpu uses to find the format.
func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".tif", ".tiff", ".webp":
		return true
	}
	return false
}

// importable lets pdfcpu decode an image before the work, and gives the PDF of this image.
// pdfcpu copies a JPEG without a look at its end, so the client reads its frame.
func (c *Client) importable(path, link string) (string, error) {
	data, err := os.ReadFile(link)
	if err != nil {
		return "", broken(err.Error())
	}
	if bytes.HasPrefix(data, []byte("\xff\xd8\xff")) && !endsJPEG(data[2:]) {
		return "", fail(CodeInvalidData, path)
	}
	dir, err := c.folder()
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, "image.pdf")
	_, err = c.must(path, line([]string{"import"}, nil, out, link)...)
	return out, err
}

// endsJPEG skips the segments before the picture, because a preview in them has its own end mark.
func endsJPEG(raw []byte) bool {
	for len(raw) >= 4 && raw[0] == 0xff {
		if raw[1] == 0xff {
			raw = raw[1:]
			continue
		}
		if raw[1] == 0xda {
			return bytes.Contains(raw, []byte("\xff\xd9"))
		}
		size := 2 + int(binary.BigEndian.Uint16(raw[2:]))
		if size > len(raw) {
			return false
		}
		raw = raw[size:]
	}
	return false
}

// imageSize reads the size of an image from the PDF that importable made of it.
func (c *Client) imageSize(path string) (Image, error) {
	d, err := c.open(path, path, nil)
	if err != nil {
		return Image{}, err
	}
	all, err := c.images(d)
	if err == nil && len(all) == 0 {
		err = broken("image of the imported picture")
	}
	if err != nil {
		return Image{}, err
	}
	return all[0], nil
}

// Import turns each image into one page or more.
func (c *Client) Import(t Target, images []string, layout string) (Written, error) {
	links := make([]string, 0, len(images))
	for _, path := range images {
		if !isImage(path) {
			return Written{}, usage("image", path)
		}
		link, err := c.stage(path, "")
		if err != nil {
			return Written{}, err
		}
		if _, err := c.importable(path, link); err != nil {
			return Written{}, err
		}
		links = append(links, link)
	}
	return c.newPDF(t, images, nil, func(out string) error {
		operands := []string{out}
		if layout != "" {
			operands = []string{layout, out}
		}
		_, err := c.must(layout, line([]string{"import"}, nil, append(operands, links...)...)...)
		return err
	}, func(w *Written) error {
		if w.Doc.Info.Pages < len(images) {
			return broken("pages of the new PDF")
		}
		w.Facts["image_count"] = len(images)
		return nil
	})
}

// Image is one image on one page. Object is its number inside the PDF.
type Image struct {
	Page    int    `json:"page"`
	Object  int    `json:"object"`
	ID      string `json:"id"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Filters string `json:"filters"`
}

var imageCount = regexp.MustCompile(`(?m)^(\d+) images available`)

// images reads the table of pdfcpu images list. A row gives the page only when it changes.
func (c *Client) images(d Doc) ([]Image, error) {
	r, err := c.must(d.Path, append(append([]string{"images", "list"}, d.auth...), "--", d.link)...)
	if err != nil {
		return nil, err
	}
	count := imageCount.FindSubmatch(r.stdout)
	if count == nil {
		return nil, broken("pdfcpu images list")
	}
	found, page := []Image{}, 0
	for _, row := range strings.Split(string(r.stdout), "\n") {
		cells := strings.Split(row, "│")
		if len(cells) != 9 || strings.Contains(cells[1], "Obj#") {
			continue
		}
		var n [4]int
		for i, column := range []int{0, 1, 4, 5} {
			text := strings.TrimSpace(cells[column])
			if column == 0 && text == "" {
				n[0] = page
				continue
			}
			if n[i], err = strconv.Atoi(text); err != nil {
				return nil, broken("pdfcpu images list")
			}
		}
		page = n[0]
		found = append(found, Image{n[0], n[1], strings.TrimSpace(cells[2]), n[2], n[3], strings.TrimSpace(cells[8])})
	}
	if fmt.Sprint(CountImages(found)) != string(count[1]) {
		return nil, broken("pdfcpu images list")
	}
	return found, nil
}

// CountImages counts the image objects. One object can be on several pages.
func CountImages(all []Image) int {
	objects := map[int]bool{}
	for _, one := range all {
		objects[one.Object] = true
	}
	return len(objects)
}

var imageObject = regexp.MustCompile(`/Subtype\s*/Image[^A-Za-z]`)

// storedImages counts the image objects in the bytes of a PDF.
// pdfcpu images list joins equal images before it counts, so it cannot show what optimize drops.
func storedImages(d Doc) (int, error) {
	data, err := os.ReadFile(d.link)
	if err != nil {
		return 0, broken(err.Error())
	}
	return len(imageObject.FindAll(data, -1)), nil
}

// pictures gives the content of each image as text, in order.
func (c *Client) pictures(d Doc) ([]string, error) {
	dir, err := c.folder()
	if err != nil {
		return nil, err
	}
	if _, err := c.must(d.Path, line([]string{"extract"}, []string{"--mode=image"}, d.link, dir)...); err != nil {
		return nil, err
	}
	names, err := files(dir)
	if err != nil {
		return nil, err
	}
	all := make([]string, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, broken(err.Error())
		}
		all = append(all, string(data))
	}
	slices.Sort(all)
	return all, nil
}

// Images lists the images of a PDF.
func (c *Client) Images(path string) ([]Image, error) {
	d, err := c.Open(path)
	if err != nil {
		return nil, err
	}
	return c.images(d)
}

// UpdateImage replaces one image object by a new image of the same width and height, as pdfcpu asks.
func (c *Client) UpdateImage(e Edit, picture string, object int) (Written, error) {
	d, err := c.Open(e.Source)
	if err != nil {
		return Written{}, err
	}
	before, err := c.images(d)
	if err != nil {
		return Written{}, err
	}
	at := -1
	for i, one := range before {
		if one.Object == object {
			at = i
			break
		}
	}
	switch {
	case !isImage(picture):
		return Written{}, usage("image", picture)
	case at < 0:
		return Written{}, fail(CodeItemNotFound, fmt.Sprint(object))
	}
	link, err := c.stage(picture, "")
	if err != nil {
		return Written{}, err
	}
	imported, err := c.importable(picture, link)
	if err != nil {
		return Written{}, err
	}
	size, err := c.imageSize(imported)
	if err != nil {
		return Written{}, err
	}
	if before[at].Width != size.Width || before[at].Height != size.Height {
		return Written{}, usage("image_size", picture)
	}
	old, err := c.pictures(d)
	if err != nil {
		return Written{}, err
	}
	return c.newPDF(e.Target, []string{e.Source, picture}, nil, func(out string) error {
		_, err := c.must(e.Source, line([]string{"images", "update"}, nil, d.link, link, out, fmt.Sprint(object))...)
		return err
	}, func(w *Written) error {
		w.Before = d
		after, err := c.images(w.Doc)
		if err != nil {
			return err
		}
		if len(after) != len(before) {
			return broken("images of the new PDF")
		}
		fresh, err := c.pictures(w.Doc)
		if err != nil {
			return err
		}
		w.Facts["image_count"], w.Facts["image_width"], w.Facts["image_height"] = CountImages(after), after[at].Width, after[at].Height
		w.Facts["image_changed"] = !slices.Equal(old, fresh)
		return samePages(w)
	})
}
