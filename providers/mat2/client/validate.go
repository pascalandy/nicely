package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image/png"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const limit = 16 << 20

func css(data []byte) []byte {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil
	}
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	// Only remove comments outside strings and functions, at boundaries
	// where deletion cannot turn two CSS tokens into one.
	clean := make([]byte, 0, len(data))
	var quote byte
	depth := 0
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if ch == '\\' || bytes.HasPrefix(data[i:], []byte("*/")) {
			return nil
		}
		if bytes.HasPrefix(data[i:], []byte("/*")) {
			if quote != 0 || depth != 0 {
				return nil
			}
			n := bytes.Index(data[i+2:], []byte("*/"))
			if n < 0 {
				return nil
			}
			i += n + 3
			if len(clean) > 0 && i+1 < len(data) && !boundary(clean[len(clean)-1]) && !boundary(data[i+1]) {
				return nil
			}
			continue
		}
		if quote != 0 {
			switch ch {
			case quote:
				quote = 0
			case '\n', '\f':
				return nil
			}
		} else {
			switch ch {
			case '"', '\'':
				quote = ch
			case '(':
				depth++
			case ')':
				depth--
				if depth < 0 {
					return nil
				}
			}
		}
		clean = append(clean, ch)
	}
	if quote != 0 || depth != 0 {
		return nil
	}
	return clean
}

func boundary(b byte) bool {
	return strings.IndexByte(" \t\n\f{};", b) >= 0
}

func validPNG(data []byte) bool {
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(c.Width)*int64(c.Height) > 4<<20 {
		return false
	}
	r := bytes.NewReader(data)
	_, err = png.Decode(r)
	return err == nil && r.Len() == 0
}

var member = regexp.MustCompile(`^[a-zA-Z0-9_-]+\.(css|zzz|bin|dat)$`)

func members(data []byte, policy string, source bool) map[string][]byte {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 256 || len(data) < 22 || !bytes.Equal(data[len(data)-22:len(data)-18], []byte("PK\x05\x06")) {
		return nil
	}
	result := map[string][]byte{}
	left := int64(limit)
	seen := map[string]bool{}
	for _, f := range z.File {
		if !member.MatchString(f.Name) || !f.Mode().IsRegular() || seen[f.Name] || f.UncompressedSize64 > uint64(left) {
			return nil
		}
		seen[f.Name] = true
		r, err := f.Open()
		if err != nil {
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(r, left+1))
		_ = r.Close()
		if err != nil || int64(len(b)) > left {
			return nil
		}
		left -= int64(len(b))
		if strings.HasSuffix(f.Name, ".css") {
			clean := css(b)
			if len(clean) == 0 {
				return nil
			}
			if source {
				b = clean
			}
		} else if source {
			if policy == "abort" {
				return nil
			}
			if policy == "omit" {
				continue
			}
		}
		result[f.Name] = b
	}
	return result
}

func valid(ext string, data []byte, policy string) bool {
	switch ext {
	case ".css":
		return len(css(data)) > 0
	case ".png":
		return validPNG(data)
	case ".zip":
		return len(members(data, policy, true)) > 0
	}
	return false
}

func matches(ext string, src, dst []byte, policy string) bool {
	switch ext {
	case ".css":
		return bytes.Equal(css(src), dst)
	case ".zip":
		a, b := members(src, policy, true), members(dst, policy, false)
		if len(a) == 0 || len(a) != len(b) {
			return false
		}
		for k, v := range a {
			if _, ok := b[k]; !ok || !bytes.Equal(v, b[k]) {
				return false
			}
		}
		return true
	case ".png":
		return pixels(src, dst)
	}
	return false
}

func pixels(src, dst []byte) bool {
	if !validPNG(dst) || hasMetadata(dst) {
		return false
	}
	a, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return false
	}
	b, err := png.Decode(bytes.NewReader(dst))
	if err != nil || a.Bounds() != b.Bounds() {
		return false
	}
	for y := 0; y < a.Bounds().Dy(); y++ {
		for x := 0; x < a.Bounds().Dx(); x++ {
			r, g, bl, al := a.At(x, y).RGBA()
			u, v, w, t := b.At(x, y).RGBA()
			if r != u || g != v || bl != w || al != t {
				return false
			}
		}
	}
	return true
}

func extension(path string) string { return strings.ToLower(filepath.Ext(path)) }

// Inspect chunk types only after the complete PNG has decoded.
func hasMetadata(data []byte) bool {
	for pos := 8; pos+12 <= len(data); {
		switch string(data[pos+4 : pos+8]) {
		case "tEXt", "zTXt", "iTXt", "eXIf", "tIME":
			return true
		}
		pos += 12 + int(binary.BigEndian.Uint32(data[pos:]))
	}
	return false
}
