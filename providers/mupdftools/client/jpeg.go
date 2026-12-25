package client

import (
	"bytes"
	"errors"
	"image/jpeg"
	"os"
)

// maxPixels keeps the decoder from a huge image that a small file declares.
const maxPixels = 178_956_970

// intactJPEG refuses a JPEG file with damaged data, which MuPDF draws without a word.
// Another file, and a kind of JPEG that Go does not know, pass to mutool.
func intactJPEG(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return true
	}
	var unknown jpeg.UnsupportedError
	size, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err == nil && size.Width*size.Height <= maxPixels {
		_, err = jpeg.Decode(bytes.NewReader(data))
	}
	return err == nil || errors.As(err, &unknown)
}
