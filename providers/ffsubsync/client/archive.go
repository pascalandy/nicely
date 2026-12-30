package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Keep the replay inputs and result, dropping the dated folder and host-specific log.
func (r Request) diagnostic(dir, stage string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		f, err := os.Open(dir + e.Name())
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		b, err := readBounded(f)
		if err != nil {
			return err
		}
		data, err := r.archiveFiles(b)
		if err != nil {
			return err
		}
		return os.WriteFile(stage, data, 0o600)
	}
	return io.ErrUnexpectedEOF
}

func (r Request) checkArchive(b []byte) error {
	canonical, err := r.archiveFiles(b)
	if err != nil || !bytes.Equal(canonical, b) {
		return ErrInput
	}
	return nil
}

func (r Request) archiveFiles(b []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	raw, err := readBounded(gz)
	if err != nil {
		return nil, err
	}
	reader := tar.NewReader(bytes.NewReader(raw))
	files := map[string][]byte{}
	for {
		h, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		name := filepath.Base(h.Name)
		if name == "ffsubsync.log" {
			continue
		}
		if h.Typeflag != tar.TypeReg || files[name] != nil {
			return nil, ErrInput
		}
		data, err := readBounded(reader)
		if err != nil {
			return nil, err
		}
		switch name {
		case "reference.npz":
			if cache(data) != nil {
				return nil, ErrInput
			}
		case "reference.srt", "input.srt", "aligned.srt":
			if len(parseCues(data)) == 0 {
				return nil, ErrInput
			}
		default:
			return nil, ErrInput
		}
		files[name] = data
	}
	if files["input.srt"] == nil || files["aligned.srt"] == nil || files["reference.srt"] == nil && files["reference.npz"] == nil {
		return nil, ErrInput
	}
	if !slices.Equal(parseCues(files["input.srt"]), r.input) || !r.matches(files["aligned.srt"]) || !slices.Equal(parseCues(files["reference.srt"]), r.reference) {
		return nil, ErrResult
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	tw := tar.NewWriter(w)
	for _, name := range []string{"reference.srt", "reference.npz", "input.srt", "aligned.srt"} {
		if data := files[name]; data != nil {
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data))}); err != nil {
				return nil, err
			}
			if _, err := tw.Write(data); err != nil {
				return nil, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
