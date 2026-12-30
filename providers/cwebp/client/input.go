package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

var (
	invalid    = &InvalidError{errors.New("invalid encoder parameters")}
	blendColor = regexp.MustCompile("^[0-9a-fA-F]{6}$")
)

func numbers(value string, count int) ([]string, error) {
	parts := strings.Split(value, ",")
	if len(parts) != count {
		return nil, invalid
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 16383 || i >= count-2 && n == 0 {
			return nil, invalid
		}
		parts[i] = strconv.Itoa(n)
	}
	return parts, nil
}

func prepare(input string, f map[string]string) ([]string, error) {
	if err := platform.CheckRegularInput(input); err != nil {
		return nil, &InvalidError{err}
	}
	file, err := os.Open(input)
	if err != nil {
		return nil, &InvalidError{err}
	}
	defer func() { _ = file.Close() }()
	var args []string
	if y := f["yuv"]; y != "" {
		dims, err := numbers(y, 2)
		if err != nil {
			return nil, err
		}
		w, _ := strconv.Atoi(dims[0])
		h, _ := strconv.Atoi(dims[1])
		info, err := file.Stat()
		if err != nil || info.Size() != int64(w*h+2*((w+1)/2)*((h+1)/2)) {
			return nil, &InvalidMediaError{input}
		}
		args = append(args, "-s", dims[0], dims[1])
	} else if !intact(file) {
		return nil, &InvalidMediaError{input}
	}
	for _, pair := range [][2]string{{"quality", "-q"}, {"near-lossless", "-near_lossless"}} {
		if v := f[pair[0]]; v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 100 {
				return nil, invalid
			}
			args = append(args, pair[1], strconv.Itoa(n))
		}
	}
	if f["lossless"] == "true" {
		if f["near-lossless"] != "" {
			return nil, invalid
		}
		args = append(args, "-lossless")
	}
	if f["no-alpha"] == "true" {
		args = append(args, "-noalpha")
	}
	if v := f["blend"]; v != "" {
		if f["no-alpha"] == "true" || !blendColor.MatchString(v) {
			return nil, invalid
		}
		args = append(args, "-blend_alpha", "0x"+v)
	}
	if v := f["metadata"]; v != "" {
		if !slices.Contains([]string{"none", "all", "exif", "icc", "xmp"}, v) {
			return nil, invalid
		}
		args = append(args, "-metadata", v)
	}
	for _, k := range []string{"crop", "resize"} {
		if v := f[k]; v != "" {
			count := 2
			if k == "crop" {
				count = 4
			}
			parts, err := numbers(v, count)
			if err != nil {
				return nil, err
			}
			args = append(append(args, "-"+k), parts...)
		}
	}
	return args, nil
}

func intact(f *os.File) bool {
	var prefix [12]byte
	n, _ := f.ReadAt(prefix[:], 0)
	switch {
	case bytes.HasPrefix(prefix[:n], []byte("\x89PNG")):
		if _, err := png.Decode(f); err != nil {
			return false
		}
		return validPNG(f)
	case bytes.HasPrefix(prefix[:n], []byte{255, 216}):
		_, err := jpeg.Decode(f)
		return err == nil
	case string(prefix[:4]) == "RIFF":
		return checkWebP(f) == nil
	case n >= 2 && prefix[0] == 'P' && (prefix[1] == '5' || prefix[1] == '6' || prefix[1] == '7'):
		return checkPNM(f) == nil
	}
	return n > 0
}

func validPNG(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	size := info.Size()
	var chunk [8]byte
	for offset := int64(8); ; {
		if size-offset < 12 {
			return false
		}
		if _, err := f.ReadAt(chunk[:], offset); err != nil {
			return false
		}
		length := int64(binary.BigEndian.Uint32(chunk[:]))
		if length > size-offset-12 {
			return false
		}
		next := offset + 12 + length
		switch string(chunk[4:]) {
		case "acTL":
			return false
		case "IEND":
			return length == 0 && next == size
		}
		offset = next
	}
}

func checkWebP(r io.Reader) error {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WEBP" {
		return errors.New("invalid WebP")
	}
	size := int64(binary.LittleEndian.Uint32(h[4:])) - 4
	seen := false
	for size > 0 {
		if _, err := io.ReadFull(r, h[:8]); err != nil {
			return err
		}
		rawLen := int64(binary.LittleEndian.Uint32(h[4:]))
		length := rawLen + rawLen%2
		fourCC := string(h[:4])
		if length+8 > size || fourCC == "ANIM" || fourCC == "ANMF" {
			return errors.New("invalid still image chunk")
		}
		if fourCC == "VP8X" {
			if rawLen != 10 {
				return errors.New("invalid VP8X chunk")
			}
			var vp8x [10]byte
			if _, err := io.ReadFull(r, vp8x[:]); err != nil {
				return err
			}
			if vp8x[0]&0x02 != 0 {
				return errors.New("animated WebP is not supported")
			}
			size -= 8 + length
			continue
		}
		if fourCC == "VP8 " || fourCC == "VP8L" {
			if seen || length < 6 {
				return errors.New("invalid image payload")
			}
			seen = true
		}
		if _, err := io.CopyN(io.Discard, r, length); err != nil {
			return err
		}
		size -= 8 + length
	}
	if n, err := io.Copy(io.Discard, r); err != nil || n != 0 || !seen {
		return errors.New("invalid container length")
	}
	return nil
}
