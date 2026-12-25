package client

import (
	"bufio"
	"bytes"
	"errors"
	"image/jpeg"
	"io"
	"math"
	"os"
)

// maxPixels keeps the decoder from a huge image that a small file declares.
const maxPixels = 178_956_970

// intactJPEG refuses a JPEG file with damaged data, which MuPDF draws without a word.
// Another file, and a kind of JPEG that Go does not know, pass to mutool.
func intactJPEG(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return true
	}
	defer func() { _ = file.Close() }()
	start := make([]byte, 3)
	if _, err := io.ReadFull(file, start); err != nil || !bytes.Equal(start, []byte{0xff, 0xd8, 0xff}) {
		return true
	}
	whole := func() io.Reader { return bufio.NewReader(io.NewSectionReader(file, 0, math.MaxInt64)) }
	var unknown jpeg.UnsupportedError
	size, err := jpeg.DecodeConfig(whole())
	if err == nil && size.Width*size.Height <= maxPixels {
		_, err = jpeg.Decode(whole())
	}
	return err == nil || errors.As(err, &unknown)
}
