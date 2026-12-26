package client

import (
	"bytes"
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
	head, err := start(path)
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

// start gives the first bytes of a file.
func start(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &UsageError{"input", err.Error()}
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 4096)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, &UsageError{"input", err.Error()}
	}
	return head[:n], nil
}
