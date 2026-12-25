package client

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Image describes one decoded frame.
type Image struct {
	Format               string
	Width, Height, Depth int
	Colors, Quality      int
	Alpha                bool
	Signature            string
	// ticks is the time of the frame, in the unit of its format.
	ticks int
	// foreign marks colors other than sRGB and gray, such as CMYK.
	foreign bool
}

// picture is a private copy of an input, or a private result.
type picture struct {
	path, arg string
	frames    []Image
	bytes     int64
}

// signatures holds the first bytes of each format that the provider reads.
// magick runs scripts, delegates, and network reads for others, so nothing else reaches it.
var signatures = []struct{ start, format string }{
	{"\x89PNG\r\n\x1a\n", "PNG"},
	{"\xff\xd8\xff", "JPEG"},
	{"GIF8", "GIF"},
	{"II*\x00", "TIFF"},
	{"MM\x00*", "TIFF"},
	{"II+\x00", "TIFF"},
	{"MM\x00+", "TIFF"},
	{"BM", "BMP"},
	{"\xff\x0a", "JXL"},
	{"\x00\x00\x00\x0cJXL ", "JXL"},
	{"P1", "PNM"},
	{"P2", "PNM"},
	{"P3", "PNM"},
	{"P4", "PNM"},
	{"P5", "PNM"},
	{"P6", "PNM"},
}

// brands holds the image types of an ISO media file. Any other brand is a film or an unknown file.
var brands = map[string]string{"avif": "AVIF", "heic": "HEIC", "heix": "HEIC", "mif1": "HEIC"}

func sniff(head []byte) string {
	if len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		return "WEBP"
	}
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		return brands[string(head[8:12])]
	}
	for _, s := range signatures {
		if bytes.HasPrefix(head, []byte(s.start)) {
			return s.format
		}
	}
	return ""
}

// outputs maps an extension to the format that magick writes.
var outputs = map[string]string{
	".png": "PNG", ".jpg": "JPEG", ".jpeg": "JPEG", ".gif": "GIF", ".tif": "TIFF", ".tiff": "TIFF", ".bmp": "BMP",
	".webp": "WEBP", ".avif": "AVIF", ".heic": "HEIC", ".jxl": "JXL", ".pbm": "PBM", ".pgm": "PGM", ".ppm": "PPM",
}

func outputFormat(path string) (string, error) {
	if format := outputs[strings.ToLower(filepath.Ext(path))]; format != "" {
		return format, nil
	}
	return "", invalid("format", "the output extension names no format of this command")
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return invalid("input", "%s", err)
	}
	return nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// load copies an input, then decodes it whole.
func (s *session) load(path string) (*picture, error) {
	if err := checkInput(path); err != nil {
		return nil, err
	}
	src, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, invalid("input", "%s", err)
	}
	defer func() { _ = src.Close() }()
	// magick mogrify cuts the path at its last dot to name a result, so the copy needs an extension.
	private := s.path(".in")
	dst, err := os.OpenFile(private, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dst.Close() }()
	if _, err := io.Copy(dst, src); err != nil {
		return nil, err
	}
	head := make([]byte, 12)
	n, err := dst.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	format := sniff(head[:n])
	if format == "" {
		return nil, &ImageError{path}
	}
	p, err := s.probe(format, private)
	var wrapped *WrapError
	var refused *InvalidError
	switch {
	case errors.As(err, &wrapped), errors.As(err, &refused):
		return nil, err
	case err != nil:
		return nil, &ImageError{path}
	}
	if p.bytes, err = fileSize(private); err != nil {
		return nil, err
	}
	switch {
	case slices.ContainsFunc(p.frames, func(i Image) bool { return i.foreign }):
		// magick negates and compares ink values as if they were RGB colors. The ink profile fits no RGB image.
		return p, s.redraw(p, "-colorspace", "sRGB", "+profile", "icc")
	case (format == "GIF" || format == "WEBP") && len(p.frames) > 1:
		// A frame of these formats can hold only the part that changed.
		return p, s.redraw(p, "-coalesce")
	}
	return p, nil
}

// redraw replaces the private copy of an input by an equal picture that magick handles right.
func (s *session) redraw(p *picture, how ...string) error {
	whole := s.path(".miff")
	if _, err := s.magick(append(append([]string{p.arg}, how...), "MIFF:"+whole)...); err != nil {
		return err
	}
	full, err := s.probe("MIFF", whole)
	if err != nil {
		return err
	}
	if len(full.frames) != len(p.frames) {
		return drift("another number of frames")
	}
	for i := range full.frames {
		full.frames[i].Format, full.frames[i].Quality = p.frames[i].Format, p.frames[i].Quality
	}
	p.path, p.arg, p.frames = full.path, full.arg, full.frames
	return nil
}

func (s *session) loadAll(paths []string) ([]*picture, error) {
	list := make([]*picture, len(paths))
	for i, path := range paths {
		var err error
		if list[i], err = s.load(path); err != nil {
			return nil, err
		}
	}
	return list, nil
}

const probeFormat = `%m|%w|%h|%z|%k|%A|%Q|%#|%[colorspace]|%T\n`

// The name of a format can end with the number of its version, such as BMP3 or TIFF64.
var probeLine = regexp.MustCompile(`^([A-Z]+)[0-9]*\|([0-9]+)\|([0-9]+)\|([0-9]+)\|([0-9]+)\|([A-Za-z]+)\|([0-9]+)\|([0-9a-f]{64})\|([A-Za-z0-9]+)\|([0-9]+)$`)

// probe reads every pixel of a private file, because the signature needs them all.
func (s *session) probe(format, path string) (*picture, error) {
	p := &picture{path: path, arg: format + ":" + path}
	out, err := s.magick("identify", "-format", probeFormat, p.arg)
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(out) {
		parts := probeLine.FindStringSubmatch(strings.TrimSpace(line))
		if parts == nil {
			return nil, drift("identify")
		}
		img := Image{
			Format: strings.ToLower(parts[1]), Alpha: parts[6] != "Undefined", Signature: parts[8],
			foreign: parts[9] != "sRGB" && parts[9] != "Gray",
		}
		for i, to := range map[int]*int{2: &img.Width, 3: &img.Height, 4: &img.Depth, 5: &img.Colors, 7: &img.Quality, 10: &img.ticks} {
			if *to, err = strconv.Atoi(parts[i]); err != nil {
				return nil, drift("identify")
			}
		}
		if img.Width < 1 || img.Height < 1 {
			return nil, drift("identify")
		}
		// For other formats, magick prints a default.
		if img.Format != "jpeg" {
			img.Quality = 0
		}
		p.frames = append(p.frames, img)
	}
	if len(p.frames) == 0 {
		return nil, drift("identify")
	}
	return p, nil
}

// single refuses an image with several frames, because magick would take one and drop the others.
func (p *picture) single() error {
	if len(p.frames) > 1 {
		return invalid("single", "the image has %d frames", len(p.frames))
	}
	return nil
}
