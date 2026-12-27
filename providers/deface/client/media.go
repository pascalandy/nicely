// Package client validates local media and runs deface.
package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

const maxBytes = 128 << 20

var errMedia = errors.New("invalid media")

type media struct {
	picture image.Image
	exif    []byte
	frames  int
	audio   bool
}

func read(path string) (media, error) {
	if platform.CheckRegularInput(path) != nil || strings.HasPrefix(path, "<") || strings.Contains(path, "://") || strings.HasPrefix(path, "~") {
		return media{}, errMedia
	}
	f, err := os.Open(path)
	if err != nil {
		return media{}, err
	}
	defer func() { _ = f.Close() }()
	return decode(f, filepath.Ext(path))
}

func decode(r io.Reader, ext string) (media, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return media{}, errMedia
	}
	if ext == ".mp4" {
		return movie(data)
	}
	if ext != ".png" || len(data) < 33 || data[24] != 8 || data[25] != 2 {
		return media{}, errMedia
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return media{}, errMedia
	}
	buf := bytes.NewReader(data)
	im, err := png.Decode(buf)
	if err != nil || buf.Len() != 0 {
		return media{}, errMedia
	}
	m := media{picture: im, frames: 1}
	for b := data[8:]; len(b) > 0; {
		if len(b) < 12 {
			return media{}, errMedia
		}
		n := int(binary.BigEndian.Uint32(b))
		if n > len(b)-12 {
			return media{}, errMedia
		}
		switch string(b[4:8]) {
		case "acTL":
			return media{}, errMedia
		case "eXIf":
			m.exif = bytes.Clone(b[8 : 8+n])
		}
		b = b[n+12:]
	}
	return m, nil
}

func (m media) compare(out media, audio, metadata bool) (int, error) {
	if m.frames != out.frames || out.audio != audio || metadata && !bytes.Equal(m.exif, out.exif) || !metadata && len(out.exif) > 0 {
		return 0, errMedia
	}
	if m.picture == nil {
		return -1, nil
	}
	bounds := m.picture.Bounds()
	if out.picture.Bounds() != bounds {
		return 0, errMedia
	}
	changed := 0
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			if m.picture.At(x, y) != out.picture.At(x, y) {
				changed++
			}
		}
	}
	return changed, nil
}
