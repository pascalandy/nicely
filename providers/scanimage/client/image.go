package client

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image/color"
	"image/jpeg"
	"io"
	"strings"
)

// Image holds the size of one page. Bits counts the bits of a pixel over all its channels.
type Image struct{ Width, Height, Bits int }

// formats names each format of scanimage, with the file extensions that select it.
var formats = map[string][]string{"pnm": {".pnm", ".pgm", ".pbm", ".ppm"}, "tiff": {".tif", ".tiff"}, "png": {".png"}, "jpeg": {".jpg", ".jpeg"}}

func formatOf(format, extension string) (string, bool) {
	if format != "" {
		_, ok := formats[format]
		return format, ok
	}
	for name, extensions := range formats {
		for _, e := range extensions {
			if strings.EqualFold(e, extension) {
				return name, true
			}
		}
	}
	return "", false
}

var errImage = errors.New("damaged image")

// readImage reads one whole image, and refuses missing or extra bytes.
func readImage(format string, r io.Reader) (Image, error) {
	in := bufio.NewReaderSize(r, 1<<16)
	var img Image
	var err error
	switch format {
	case "png":
		img, err = readPNG(in)
	case "jpeg":
		img, err = readJPEG(in)
	case "tiff":
		img, err = readTIFF(in)
	default:
		img, err = readPNM(in)
	}
	if err != nil {
		return Image{}, fmt.Errorf("%w: %w", errImage, err)
	}
	if _, err := in.ReadByte(); err != io.EOF || img.Width < 1 || img.Height < 1 {
		return Image{}, errImage
	}
	return img, nil
}

// bytesOf counts the bytes of the pixels, with each row padded to whole bytes.
func (i Image) bytesOf() int64 { return (int64(i.Width)*int64(i.Bits) + 7) / 8 * int64(i.Height) }

func skip(r io.Reader, n int64) error {
	_, err := io.CopyN(io.Discard, r, n)
	return err
}

func readPNM(r *bufio.Reader) (Image, error) {
	var kind string
	var img Image
	if _, err := fmt.Fscanf(r, "%2s\n", &kind); err != nil {
		return img, err
	}
	if line, err := r.ReadString('\n'); err != nil || !strings.HasPrefix(line, "#") {
		return img, errImage
	}
	if _, err := fmt.Fscanf(r, "%d %d\n", &img.Width, &img.Height); err != nil {
		return img, err
	}
	channels := map[string]int{"P4": 1, "P5": 1, "P6": 3}[kind]
	if channels == 0 {
		return img, errImage
	}
	img.Bits = 1
	if kind != "P4" {
		most := 0
		if _, err := fmt.Fscanf(r, "%d\n", &most); err != nil {
			return img, err
		}
		if img.Bits = 8 * channels; most > 255 {
			img.Bits *= 2
		}
	}
	return img, skip(r, img.bytesOf())
}

// readTIFF reads the header that scanimage writes: one directory, then one strip without compression.
func readTIFF(r *bufio.Reader) (Image, error) {
	var img Image
	head, err := r.Peek(10)
	if err != nil {
		return img, err
	}
	var order binary.ByteOrder = binary.BigEndian
	if bytes.HasPrefix(head, []byte("II*\x00\b\x00\x00\x00")) {
		order = binary.LittleEndian
	} else if !bytes.HasPrefix(head, []byte("MM\x00*\x00\x00\x00\b")) {
		return img, errImage
	}
	count := int(order.Uint16(head[8:]))
	if head, err = r.Peek(10 + 12*count); err != nil {
		return img, err
	}
	tags := map[uint16]int64{}
	for at := 10; at < len(head); at += 12 {
		value := int64(order.Uint32(head[at+8:]))
		if order.Uint16(head[at+2:]) == 3 && order.Uint32(head[at+4:]) == 1 {
			value = int64(order.Uint16(head[at+8:]))
		}
		tags[order.Uint16(head[at:])] = value
	}
	samples, depth := tags[277], tags[258]
	if samples == 3 { // Tag 258 then holds the place of one depth per channel.
		if depth < 0 || depth+2 > 1<<15 {
			return img, errImage
		}
		if head, err = r.Peek(int(depth) + 2); err != nil {
			return img, err
		}
		depth = int64(order.Uint16(head[depth:]))
	}
	img = Image{Width: int(tags[256]), Height: int(tags[257]), Bits: int(samples * depth)}
	if tags[259] != 1 || tags[279] != img.bytesOf() || tags[279] == 0 {
		return img, errImage
	}
	return img, skip(r, tags[273]+tags[279])
}

func readJPEG(r *bufio.Reader) (Image, error) {
	end := &lastBytes{}
	in := io.TeeReader(r, end)
	decoded, err := jpeg.Decode(in)
	if err != nil {
		return Image{}, err
	}
	// The decoder reads past the image, so the end marker must also end the file.
	if _, err := io.Copy(io.Discard, in); err != nil || string(end.kept) != "\xff\xd9" {
		return Image{}, errors.Join(errImage, err)
	}
	img := Image{Width: decoded.Bounds().Dx(), Height: decoded.Bounds().Dy(), Bits: 24}
	if decoded.ColorModel() == color.GrayModel {
		img.Bits = 8
	}
	return img, nil
}

// readPNG checks each chunk and counts the pixels, without keeping a large page in memory.
func readPNG(r *bufio.Reader) (Image, error) {
	var img Image
	head := make([]byte, 8)
	if _, err := io.ReadFull(r, head); err != nil || string(head) != "\x89PNG\r\n\x1a\n" {
		return img, errImage
	}
	c := &chunks{r: r}
	if err := c.next(); err != nil || c.kind != "IHDR" || c.left != 13 {
		return img, errImage
	}
	header := make([]byte, 13)
	if _, err := io.ReadFull(c, header); err != nil {
		return img, err
	}
	channels := map[byte]int{0: 1, 2: 3}[header[9]]
	img = Image{int(binary.BigEndian.Uint32(header)), int(binary.BigEndian.Uint32(header[4:])), channels * int(header[8])}
	if img.Bits == 0 || header[12] != 0 {
		return img, errImage
	}
	for c.kind != "IDAT" {
		if err := c.next(); err != nil || c.kind == "IEND" {
			return img, errImage
		}
	}
	c.data = true
	pixels, err := zlib.NewReader(c)
	if err != nil {
		return img, err
	}
	// Each row starts with one byte that names its filter.
	if n, err := io.Copy(io.Discard, pixels); err != nil || n != img.bytesOf()+int64(img.Height) {
		return img, errors.Join(errImage, err)
	}
	c.data = false
	for c.kind != "IEND" {
		if err := c.next(); err != nil {
			return img, err
		}
	}
	return img, c.finish()
}

// chunks reads the content of PNG chunks, and checks the sum of each one.
type chunks struct {
	r    *bufio.Reader
	kind string
	left int64
	sum  uint32
	// data joins the IDAT chunks into one stream.
	data bool
}

func (c *chunks) finish() error {
	if _, err := io.CopyN(io.Discard, onlyRead{c}, c.left); err != nil {
		return err
	}
	var sum [4]byte
	if _, err := io.ReadFull(c.r, sum[:]); err != nil {
		return err
	}
	if binary.BigEndian.Uint32(sum[:]) != c.sum {
		return errImage
	}
	return nil
}

func (c *chunks) next() error {
	if c.kind != "" {
		if err := c.finish(); err != nil {
			return err
		}
	}
	var head [8]byte
	if _, err := io.ReadFull(c.r, head[:]); err != nil {
		return err
	}
	c.left, c.kind, c.sum = int64(binary.BigEndian.Uint32(head[:])), string(head[4:]), crc32.ChecksumIEEE(head[4:])
	return nil
}

func (c *chunks) Read(p []byte) (int, error) {
	for c.left == 0 {
		if !c.data || c.kind != "IDAT" {
			return 0, io.EOF
		}
		if err := c.next(); err != nil {
			return 0, err
		}
	}
	if c.data && c.kind != "IDAT" {
		return 0, io.EOF
	}
	n, err := c.r.Read(p[:min(int64(len(p)), c.left)])
	c.left -= int64(n)
	c.sum = crc32.Update(c.sum, crc32.IEEETable, p[:n])
	return n, err
}

// lastBytes keeps the last two bytes that pass through it.
type lastBytes struct{ kept []byte }

func (l *lastBytes) Write(p []byte) (int, error) {
	l.kept = append(l.kept, p[max(0, len(p)-2):]...)
	l.kept = l.kept[max(0, len(l.kept)-2):]
	return len(p), nil
}

// onlyRead hides the other methods of a reader.
type onlyRead struct{ io.Reader }
