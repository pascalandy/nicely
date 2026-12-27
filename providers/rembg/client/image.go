package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	_ "image/jpeg"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
)

func dimensions(path string) (int, int, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return 0, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	b := bufio.NewReader(f)
	header, err := b.Peek(6)
	if err != nil {
		return 0, 0, err
	}
	// image.Decode stops after the first GIF frame, even if the trailer is missing.
	if string(header) == "GIF87a" || string(header) == "GIF89a" {
		frames, err := gif.DecodeAll(b)
		if err != nil || len(frames.Image) != 1 {
			return 0, 0, fs.ErrInvalid
		}
		if _, err = b.ReadByte(); !errors.Is(err, io.EOF) {
			return 0, 0, fs.ErrInvalid
		}
		return frames.Config.Width, frames.Config.Height, nil
	}
	im, format, err := image.Decode(b)
	if err != nil {
		return 0, 0, err
	}
	if format == "png" {
		if _, err = b.ReadByte(); !errors.Is(err, io.EOF) || !stillPNG(f) {
			return 0, 0, fs.ErrInvalid
		}
	}
	return im.Bounds().Dx(), im.Bounds().Dy(), nil
}

// The PNG decoder ignores animation control chunks. Inspect the chunk headers
// up to the first IDAT, before which an APNG must declare its animation.
func stillPNG(f *os.File) bool {
	var header [8]byte
	for offset := int64(8); ; offset += 12 + int64(binary.BigEndian.Uint32(header[:4])) {
		if _, err := f.ReadAt(header[:], offset); err != nil {
			return false
		}
		switch string(header[4:]) {
		case "acTL":
			return false
		case "IDAT":
			return true
		}
	}
}
