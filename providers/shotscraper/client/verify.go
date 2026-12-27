package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/pdf"
)

func verify(command string, src io.Reader) error {
	b, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	switch strings.TrimPrefix(command, "shotscraper ") {
	case "pdf":
		return pdf.Verify(b)
	case "shot":
		return imageSize(b, 1280, 720)
	case "crop":
		return imageSize(b, 0, 0)
	case "html":
		b = bytes.TrimSpace(b)
		if utf8.Valid(b) && bytes.HasSuffix(b, []byte("</html>")) && bytes.Contains(b, []byte("<html")) {
			return nil
		}
	case "javascript":
		if json.Valid(b) {
			return nil
		}
	case "accessibility":
		var nodes []any
		if json.Unmarshal(b, &nodes) == nil {
			return nil
		}
	case "har":
		return archive(b)
	case "requests":
		for line := range bytes.Lines(bytes.TrimSpace(b)) {
			var req struct{ Method, URL string }
			if json.Unmarshal(line, &req) != nil || req.Method == "" || req.URL == "" {
				return errRender
			}
		}
		if len(bytes.TrimSpace(b)) > 0 {
			return nil
		}
	case "mp4":
		if validMP4(b) {
			return nil
		}
	case "video":
		if len(b) > 48 && bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) && bytes.Contains(b[:36], []byte("webm")) && binary.BigEndian.Uint64(b[40:48]) == 1<<56|uint64(len(b)-48) && bytes.Contains(b, []byte("V_VP9")) && bytes.Contains(b, []byte{0x1f, 0x43, 0xb6, 0x75}) {
			return nil
		}
	case "multi", "extract":
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e == nil && len(z.File) >= 2 {
			return nil
		}
	}
	return errRender
}

func imageSize(b []byte, w, h int) error {
	r := bytes.NewReader(b)
	cfg, err := png.DecodeConfig(r)
	if err != nil || cfg.Width > 16384 || cfg.Height > 16384 || (w != 0 && (cfg.Width != w || cfg.Height != h)) {
		return errRender
	}
	r.Reset(b)
	if _, err = png.Decode(r); err != nil || r.Len() != 0 {
		return errRender
	}
	return nil
}

func archive(b []byte) error {
	var data struct {
		Log struct {
			Version string
			Entries []struct{ Request struct{ URL string } }
		}
	}
	if json.Unmarshal(b, &data) != nil || data.Log.Version != "1.2" || len(data.Log.Entries) == 0 || !strings.HasPrefix(data.Log.Entries[0].Request.URL, "file:///") {
		return errRender
	}
	return nil
}

func bundle(cmd, dir, path string) error {
	names := []string{"small.png", "large.png"}
	if cmd == "extract" {
		files, err := os.ReadDir(dir + "/trace")
		if err != nil || len(files) == 0 {
			return errRender
		}
		names = []string{"trace.har"}
		for _, f := range files {
			if !f.Type().IsRegular() || strings.Contains(f.Name(), "\\") {
				return errRender
			}
			names = append(names, "trace/"+f.Name())
		}
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	z := zip.NewWriter(out)
	for _, name := range names {
		if err = add(z, dir, name); err != nil {
			break
		}
	}
	return errors.Join(err, z.Close(), out.Close())
}

func add(z *zip.Writer, dir, name string) error {
	b, err := os.ReadFile(dir + "/" + name)
	if err != nil {
		return err
	}
	switch name {
	case "small.png":
		err = imageSize(b, 320, 180)
	case "large.png":
		err = imageSize(b, 640, 360)
	case "trace.har":
		err = archive(b)
	}
	if err != nil {
		return err
	}
	w, err := z.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func validMP4(b []byte) bool {
	if len(b) < 8 || string(b[4:8]) != "ftyp" {
		return false
	}
	var movie, media bool
	for len(b) >= 8 {
		size := int(binary.BigEndian.Uint32(b))
		if size < 8 || size > len(b) {
			return false
		}
		switch string(b[4:8]) {
		case "moov":
			movie = bytes.Contains(b[8:size], []byte("avc1"))
		case "mdat":
			media = size > 8
		}
		b = b[size:]
	}
	return len(b) == 0 && movie && media
}
