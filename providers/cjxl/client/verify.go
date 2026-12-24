package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// checkSignature reads the published copy to its end, and checks that it starts as a JPEG XL
// codestream or container. The full decode of the stage happened before.
func checkSignature(r io.Reader) error {
	head := make([]byte, 12)
	n, _ := io.ReadFull(r, head)
	if !bytes.HasPrefix(head[:n], []byte{0xff, 0x0a}) && !bytes.Equal(head, []byte("\x00\x00\x00\x0cJXL \r\n\x87\n")) {
		return errors.New("output is not JPEG XL")
	}
	_, err := io.Copy(io.Discard, r)
	return err
}

func (c Client) decode(ctx context.Context, call provider.Call, input, encoder, stage string, want image.Image) (decoded, error) {
	reader := &pamReader{want: want}
	args := []string{"--quiet", "--output_format=pam", "--output_frames", platform.FileArg(stage), "-"}
	ended, err := exec(ctx, call, c.decoder(input, encoder, args, reader))
	if err != nil {
		return decoded{}, err
	}
	if ended.Exit != 0 {
		return decoded{}, fmt.Errorf("djxl rejected the staged output with exit %d", ended.Exit)
	}
	return reader.finish()
}

// sameBytes compares what it receives with the bytes of src.
type sameBytes struct {
	src    io.Reader
	size   int64
	differ bool
}

func (s *sameBytes) Write(p []byte) (int, error) {
	if !s.differ {
		buf := make([]byte, len(p))
		_, err := io.ReadFull(s.src, buf)
		s.differ = err != nil || !bytes.Equal(buf, p)
		s.size += int64(len(p))
	}
	return len(p), nil
}

func (c Client) rebuild(ctx context.Context, call provider.Call, input, encoder, stage string) (int64, error) {
	src, err := os.Open(input)
	if err != nil {
		return 0, err
	}
	defer func() { _ = src.Close() }()
	same := &sameBytes{src: src}
	args := []string{"--quiet", "--output_format=jpeg", "--reconstruct_jpeg", platform.FileArg(stage), "-"}
	ended, err := exec(ctx, call, c.decoder(input, encoder, args, same))
	if err != nil {
		return 0, err
	}
	rest, err := io.Copy(io.Discard, src)
	if ended.Exit != 0 || same.differ || rest != 0 || err != nil {
		return 0, errors.New("the staged output does not rebuild the input JPEG")
	}
	return same.size, nil
}
