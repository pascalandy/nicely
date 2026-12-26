package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

// playlists holds the starts of the files that make FFmpeg open other files.
// fpcalc waits without end for the next part of a live playlist.
var playlists = []string{"#EXTM3U", "ffconcat version"}

// fileArg keeps FFmpeg from reading a relative path as an option, or as a protocol such as concat: or http:.
func fileArg(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return &UsageError{"input", err.Error()}
	}
	head, _, err := start(path)
	if err != nil {
		return err
	}
	text := bytes.TrimLeft(bytes.TrimPrefix(head, []byte("\ufeff")), " \t\r\n")
	for _, name := range playlists {
		if bytes.HasPrefix(text, []byte(name)) {
			return &UsageError{"playlist", "the input is a playlist: " + path}
		}
	}
	if bytes.HasPrefix(text, []byte("<")) && bytes.Contains(text, []byte("<MPD")) {
		return &UsageError{"playlist", "the input is a playlist: " + path}
	}
	return nil
}

// start gives the first bytes of a file, and its size.
func start(path string) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, &UsageError{"input", err.Error()}
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, 0, &UsageError{"input", err.Error()}
	}
	head := make([]byte, 4096)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, 0, &UsageError{"input", err.Error()}
	}
	return head[:n], info.Size(), nil
}

// cutWAV reports a WAV file that is shorter than its header states. fpcalc then prints the length
// of what remains, so nothing else shows the loss. A program that writes to a pipe states a size near the maximum.
func cutWAV(path string) (bool, error) {
	head, size, err := start(path)
	if err != nil || len(head) < 12 || string(head[:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return false, err
	}
	const header, padding, unknown = 8, 1, 0x7fff0000
	stated := int64(binary.LittleEndian.Uint32(head[4:]))
	return stated < unknown && stated+header > size+padding, nil
}
