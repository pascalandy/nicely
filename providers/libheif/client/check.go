package client

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Picture is what the decoder of an image format reads. It is empty for metadata.
type Picture struct {
	Width, Height, Depth int
	Alpha                bool
}

var errShape = errors.New("heif-dec wrote a malformed file")

// check reads one staged file whole, and records its sum for the publication.
func (l layout) check(r Request, staged string) (File, error) {
	f := File{Path: destination(r.Output, name(staged)), staged: staged}
	if err := platform.CheckRegularInput(staged); err != nil {
		return f, err
	}
	file, err := os.Open(staged)
	if err != nil {
		return f, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return f, err
	}
	if f.Bytes = info.Size(); f.Bytes == 0 {
		if r.Verb == "item" || r.Verb == "exif" || r.Verb == "xmp" {
			return f, &PartError{r.Input, r.Verb}
		}
		return f, errShape
	}
	whole := io.NewSectionReader(file, 0, f.Bytes)
	switch l.format {
	case "png":
		f.Picture, err = readPNG(whole)
	case "jpeg":
		f.Picture, err = readJPEG(whole)
	case "tiff":
		f.Picture, err = readTIFF(whole)
	case "webp":
		f.Picture, err = readWebP(whole)
	case "y4m":
		f.Picture, err = readY4M(whole)
	case "exif", "xmp":
		if !readable(l.format, whole) {
			err = &ImageError{r.Input, l.format}
		}
	}
	if err != nil {
		return f, err
	}
	if _, err := whole.Seek(0, io.SeekStart); err != nil {
		return f, err
	}
	f.sum, err = sumOf(whole)
	return f, err
}

func name(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

func sumOf(r io.Reader) (sum [32]byte, err error) {
	hash := sha256.New()
	_, err = io.Copy(hash, r)
	copy(sum[:], hash.Sum(nil))
	return sum, err
}

// publish copies the checked file to its place, and refuses a copy that differs from it.
// Files before it can take a while, so it compares the path again with the file that the caller allowed to replace.
func (f File) publish() error {
	produce := func(stage string) error {
		from, err := os.Open(f.staged)
		if err != nil {
			return err
		}
		defer func() { _ = from.Close() }()
		to, err := os.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err = io.Copy(to, from); err == nil && f.replaces && !unchanged(f.Path, f.was) {
			err = platform.ErrOutputChanged
		}
		return errors.Join(err, to.Close())
	}
	verify := func(r io.Reader) error {
		if sum, err := sumOf(r); err != nil || sum != f.sum {
			return errors.Join(errShape, err)
		}
		return nil
	}
	_, err := platform.FileOutput{Path: f.Path, Replace: f.replaces}.Publish(produce, verify)
	return err
}

// readJPEG decodes the image. heif-dec writes nothing after the end marker.
func readJPEG(r *io.SectionReader) (Picture, error) {
	var end [2]byte
	if _, err := r.ReadAt(end[:], max(0, r.Size()-2)); err != nil && !errors.Is(err, io.EOF) || end != [2]byte{0xff, 0xd9} {
		return Picture{}, errShape
	}
	img, err := jpeg.Decode(bufio.NewReader(r))
	if err != nil || img.ColorModel() != color.YCbCrModel {
		return Picture{}, errShape
	}
	return Picture{Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), Depth: 8}, nil
}

// readY4M compares the length of the file with its header, as the program writes one frame of 4:2:0 samples.
func readY4M(r *io.SectionReader) (Picture, error) {
	head := make([]byte, min(64, r.Size()))
	if _, err := io.ReadFull(r, head); err != nil {
		return Picture{}, errShape
	}
	first, rest, _ := bytes.Cut(head, []byte("\n"))
	p := Picture{Depth: 8}
	words := strings.Split(string(first), " ")
	if len(words) != 4 || words[0] != "YUV4MPEG2" || words[3] != "F30:1" || !bytes.HasPrefix(rest, []byte("FRAME\n")) {
		return p, errShape
	}
	var okWidth, okHeight bool
	p.Width, okWidth = side(words[1], "W")
	p.Height, okHeight = side(words[2], "H")
	w, h := int64(p.Width), int64(p.Height)
	samples := w*h + 2*((w+1)/2)*((h+1)/2)
	if !okWidth || !okHeight || r.Size() != int64(len(first)+len("\nFRAME\n"))+samples {
		return p, errShape
	}
	return p, nil
}

// readable checks the frame of a metadata block. The content belongs to the camera or the editor.
func readable(kind string, r *io.SectionReader) bool {
	data, err := io.ReadAll(r)
	if err != nil {
		return false
	}
	if kind == "exif" {
		return readableExif(data)
	}
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimRight(data, "\x00")))
	elements := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return elements > 0
		}
		if err != nil {
			return false
		}
		if _, starts := token.(xml.StartElement); starts {
			elements++
		}
	}
}

// readableExif walks the first directory of the TIFF structure that Exif uses.
func readableExif(data []byte) bool {
	if len(data) < 14 {
		return false
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch string(data[:4]) {
	case "II*\x00":
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return false
	}
	at := int64(order.Uint32(data[4:]))
	if at < 8 || at+2 > int64(len(data)) {
		return false
	}
	return at+2+12*int64(order.Uint16(data[at:])) <= int64(len(data))
}
