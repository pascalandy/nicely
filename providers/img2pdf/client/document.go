package client

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/pdf"
)

// Facts describes a PDF, as its bytes say. The sizes describe the first page in points, as a viewer shows it.
type Facts struct {
	Pages, Rotation, Channels, Copied, Masked int
	Width, Height, ImageWidth, ImageHeight    float64
	// Inverted tells that the first image stores its CMYK colors as a negative.
	Dated, Inverted bool
	// Boxes holds the size of each page box beside the media box.
	Boxes map[string][2]float64

	pages         []page
	info, catalog object
	badColor      bool
}

// errNoRoom reports a page or an image with a side of 0 points.
var errNoRoom = errors.New("the page or its image has no size")

type page struct {
	object      int
	size, image [2]float64
	unit        float64
	rotation    int
	channels    int
	boxes       map[string][2]float64
	inverted    bool
	archive     string
}

// object is one object of the plain file that the internal engine writes, with one key on each line.
type object struct {
	dict   string
	stream []byte
}

type objects []object

// get gives the value of a key of the outer dictionary, up to the end of its line.
func (o object) get(key string) string {
	_, after, found := strings.Cut(o.dict, "\n    /"+key+" ")
	if !found {
		return ""
	}
	value, _, _ := strings.Cut(after, "\n")
	return value
}

func (o object) number(key string) int {
	n, err := strconv.Atoi(o.get(key))
	if err != nil {
		return 0
	}
	return n
}

// at follows a reference, such as 6 0 R. A wrong reference gives an empty object.
func (all objects) at(reference string) (int, object) {
	number, _, _ := strings.Cut(reference, " ")
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 || n > len(all) {
		return 0, object{}
	}
	return n, all[n-1]
}

// split cuts a file that pdf.Verify passed at the offsets of its cross-reference table.
func split(raw []byte) (objects, string, error) {
	start := bytes.LastIndex(raw, []byte("\nxref\n0 "))
	if start < 0 {
		return nil, "", errors.New("the PDF has no plain cross-reference table")
	}
	table, trailer, found := strings.Cut(string(raw[start+len("\nxref\n"):]), "trailer\n")
	rows := strings.Split(strings.TrimSuffix(table, "\n"), "\n")
	if !found || len(rows) < 3 {
		return nil, "", errors.New("the PDF has no trailer")
	}
	rows = append(rows[2:], fmt.Sprintf("%010d", start+1))
	var all objects
	for i := range len(rows) - 1 {
		from, errFrom := strconv.Atoi(strings.SplitN(rows[i], " ", 2)[0])
		to, errTo := strconv.Atoi(strings.SplitN(rows[i+1], " ", 2)[0])
		if errFrom != nil || errTo != nil || from > to || to > len(raw) {
			return nil, "", errors.New("the PDF lists its objects in another order")
		}
		dict, stream, _ := bytes.Cut(raw[from:to], []byte("\nstream\n"))
		all = append(all, object{string(dict), bytes.TrimSuffix(stream, []byte("\nendstream\nendobj\n"))})
	}
	return all, trailer, nil
}

// readPDF verifies the file, then reads its pages. sources holds the hash of each input that must stay as it is.
func readPDF(raw []byte, sources map[[32]byte]bool) (Facts, error) {
	var d Facts
	if err := pdf.Verify(raw); err != nil {
		return d, err
	}
	all, trailer, err := split(raw)
	if err != nil {
		return d, err
	}
	end := object{dict: trailer}
	_, d.info = all.at(end.get("Info"))
	_, d.catalog = all.at(end.get("Root"))
	_, tree := all.at(d.catalog.get("Pages"))
	d.Dated = d.info.get("CreationDate")+d.info.get("ModDate") != ""
	kids := strings.Split(strings.Trim(tree.get("Kids"), "[ ]"), " R ")
	for _, kid := range kids {
		p, err := d.readPage(all, kid, sources)
		if err != nil {
			return d, fmt.Errorf("page %d: %w", len(d.pages)+1, err)
		}
		d.pages = append(d.pages, p)
	}
	d.Pages = len(d.pages)
	if d.Pages != tree.number("Count") {
		return d, errors.New("the page tree has another count")
	}
	first := d.pages[0]
	d.Rotation, d.Channels, d.Boxes = first.rotation, first.channels, map[string][2]float64{}
	d.Inverted = first.inverted
	d.Width, d.Height = turn(first.size, first.rotation)
	d.ImageWidth, d.ImageHeight = turn(first.image, first.rotation)
	for name, box := range first.boxes {
		w, h := turn(box, first.rotation)
		d.Boxes[name] = [2]float64{w, h}
	}
	return d, nil
}

func turn(size [2]float64, rotation int) (float64, float64) {
	if rotation%180 != 0 {
		return size[1], size[0]
	}
	return size[0], size[1]
}

func readBox(value string) ([2]float64, bool) {
	var n [4]float64
	fields := strings.Fields(strings.Trim(value, "[]"))
	if len(fields) != len(n) {
		return [2]float64{}, false
	}
	for i, field := range fields {
		var err error
		if n[i], err = strconv.ParseFloat(field, 64); err != nil {
			return [2]float64{}, false
		}
	}
	return [2]float64{n[2] - n[0], n[3] - n[1]}, true
}

func (d *Facts) readPage(all objects, kid string, sources map[[32]byte]bool) (page, error) {
	number, o := all.at(kid)
	p := page{object: number, unit: 1, rotation: o.number("Rotate"), boxes: map[string][2]float64{}}
	size, ok := readBox(o.get("MediaBox"))
	if !ok || size[0] <= 0 || size[1] <= 0 {
		return p, errNoRoom
	}
	if unit := o.get("UserUnit"); unit != "" {
		var err error
		if p.unit, err = strconv.ParseFloat(unit, 64); err != nil || p.unit <= 0 {
			return p, errors.New("the page has no unit")
		}
		p.archive = "size"
	}
	for _, name := range boxNames {
		if box, ok := readBox(o.get(strings.ToUpper(name[:1]) + name[1:] + "Box")); ok {
			p.boxes[name] = box
		}
	}
	_, content := all.at(o.get("Contents"))
	matrix := strings.Fields(strings.TrimPrefix(string(content.stream), "q\n"))
	_, resource, found := strings.Cut(o.dict, "/Im0 ")
	if len(matrix) < 7 || matrix[6] != "cm" || !found {
		return p, errors.New("the page shows no image")
	}
	width, errWidth := strconv.ParseFloat(matrix[0], 64)
	height, errHeight := strconv.ParseFloat(matrix[3], 64)
	if errWidth != nil || errHeight != nil || width <= 0 || height <= 0 {
		return p, errNoRoom
	}
	p.size = [2]float64{size[0] * p.unit, size[1] * p.unit}
	p.image = [2]float64{width * p.unit, height * p.unit}
	_, image := all.at(resource)
	return p, d.readImage(all, image, &p, sources)
}

// channels gives the color channels of a colorspace, and whether an embedded profile is too new for PDF/A-1b.
func (all objects) channels(space string) (int, bool) {
	switch {
	case space == "/DeviceGray", strings.HasPrefix(space, "[ /Indexed "):
		return 1, false
	case space == "/DeviceRGB":
		return 3, false
	case space == "/DeviceCMYK":
		return 4, false
	}
	if reference, found := strings.CutPrefix(space, "[ /ICCBased "); found {
		_, profile := all.at(reference)
		return profile.number("N"), len(profile.stream) < 9 || profile.stream[8] > 2
	}
	return 0, false
}

// readImage compares the stored data of an image with the colorspace and the size that the PDF declares.
func (d *Facts) readImage(all objects, o object, p *page, sources map[[32]byte]bool) error {
	channels, newProfile := all.channels(o.get("ColorSpace"))
	p.channels, p.inverted = channels, o.get("Decode") != ""
	depth, filter := o.number("BitsPerComponent"), o.get("Filter")
	stored := channels
	switch filter {
	case "/DCTDecode":
		j := readJPEG(o.stream)
		if !j.complete {
			return errors.New("the JPEG is cut")
		}
		stored = j.channels
	case "/JPXDecode":
		p.archive = "jpeg2000"
		stored = readJPEG2000(o.stream)
		if stored == 0 {
			return errors.New("the JPEG 2000 image is cut")
		}
		// One more channel is transparency. Without a colorspace, the image itself names its colors.
		if o.get("ColorSpace") == "" {
			p.channels, channels = stored, stored
		} else if stored == channels+1 {
			stored = channels
		}
	case "[ /CCITTFaxDecode ]", "/JBIG2Decode":
		stored = 1
	case "/FlateDecode":
		want := (o.number("Width")*channels*depth + 7) / 8 * o.number("Height")
		if strings.Contains(o.dict, "\n        /Predictor 15\n") {
			want += o.number("Height")
		}
		if size, err := inflated(o.stream); err != nil {
			return err
		} else if size != int64(want) {
			stored = 0
		}
	default:
		return fmt.Errorf("unknown image filter %q", filter)
	}
	if channels == 0 || stored != channels {
		d.badColor = true
		return errors.New("the image data has other color channels than its colorspace")
	}
	if (filter == "/DCTDecode" || filter == "/JPXDecode") && sources[sha256.Sum256(o.stream)] {
		d.Copied++
	}
	mask := o.get("SMask")
	switch {
	case mask != "":
		p.archive = "transparent"
		d.Masked++
	case depth > 8:
		p.archive = "depth"
	case channels == 4:
		p.archive = "cmyk"
	case newProfile:
		p.archive = "profile"
	}
	if mask == "" {
		return nil
	}
	_, soft := all.at(mask)
	inner := page{}
	return d.readImage(all, soft, &inner, sources)
}

func inflated(data []byte) (int64, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(io.Discard, r)
	return n, errors.Join(err, r.Close())
}

// checkArchive refuses what PDF/A-1b forbids and img2pdf writes all the same.
func (d Facts) checkArchive(raw []byte) error {
	for i, p := range d.pages {
		if p.archive != "" {
			return &ArchiveError{i + 1, p.archive}
		}
	}
	version := string(raw[len("%PDF-") : len("%PDF-")+3])
	if version > "1.4" || !strings.Contains(d.catalog.dict, "/S /GTS_PDFA1\n") || !strings.HasSuffix(d.catalog.get("Metadata"), " R") {
		return errors.New("the PDF does not call itself PDF/A-1b")
	}
	return nil
}
