package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/png"
	"strconv"

	"github.com/pascalandy/nicely/sdk/pdf"
)

func (r *Result) verify(data []byte, verb string, flags map[string]string) error {
	switch r.Format {
	case "svg":
		err := checkResult(data, verb != "", verb == "outline")
		if err == nil || errors.Is(err, ErrDrawing) {
			return err
		}
	case "pdf":
		if bytes.HasPrefix(data, []byte("%PDF-1.4")) && pdf.Verify(data) == nil {
			return nil
		}
	case "png":
		buf := bytes.NewReader(data)
		img, err := png.Decode(buf)
		if err != nil || buf.Len() != 0 {
			return ErrResult
		}
		r.Width, r.Height = img.Bounds().Dx(), img.Bounds().Dy()
		for key, n := range map[string]int{"width": r.Width, "height": r.Height} {
			if v := flags[key]; v != "" {
				if want, _ := strconv.Atoi(v); want != n {
					return ErrResult
				}
			}
		}
		return nil
	case "ps", "eps":
		header := "%!PS-Adobe-3.0"
		trailer := "showpage\n%%Trailer\n%%EOF"
		if r.Format == "eps" {
			header += " EPSF-3.0"
			trailer = "showpage\n%%Trailer\nend\n%%EOF"
		}
		if bytes.HasPrefix(data, []byte(header+"\n")) && bytes.Contains(data, []byte("%%EndPageSetup\n")) && bytes.HasSuffix(bytes.TrimSpace(data), []byte(trailer)) {
			return nil
		}
	case "emf", "wmf":
		if metafile(data, r.Format == "emf") {
			return nil
		}
	}
	return ErrResult
}

func metafile(b []byte, emf bool) bool {
	u := binary.LittleEndian.Uint32
	if emf {
		if len(b) < 88 || u(b) != 1 || u(b[40:]) != 0x464d4520 || int(u(b[48:])) != len(b) {
			return false
		}
		count := int(u(b[52:]))
		for len(b) >= 8 {
			n := int(u(b[4:]))
			if n < 8 || n%4 != 0 || n > len(b) {
				return false
			}
			count--
			if u(b) == 14 {
				return count == 0 && len(b) == n && n >= 20
			}
			b = b[n:]
		}
		return false
	}
	if len(b) < 46 || u(b) != 0x9ac6cdd7 || int(u(b[28:]))*2 != len(b) {
		return false
	}
	b = b[40:]
	for len(b) >= 6 {
		n := int(u(b)) * 2
		if n < 6 || n > len(b) {
			return false
		}
		if binary.LittleEndian.Uint16(b[4:]) == 0 {
			return len(b) == 6 && n == 6
		}
		b = b[n:]
	}
	return false
}
