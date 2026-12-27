package client

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"
)

func verified(term string, b []byte) bool {
	if len(b) < 100 {
		return false
	}
	has := func(s string) bool { return bytes.Contains(b, []byte(s)) }
	head := func(s string) bool { return bytes.HasPrefix(b, []byte(s)) }
	tail := func(s string) bool { return bytes.HasSuffix(bytes.TrimSpace(b), []byte(s)) }
	switch term {
	case "png", "pngcairo", "gif", "jpeg":
		r := bytes.NewReader(b)
		img, kind, e := image.Decode(r)
		if e != nil || kind != strings.TrimSuffix(term, "cairo") || r.Len() != 0 || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 480 {
			return false
		}
		origin := img.At(0, 0)
		count := 0
		for y := 0; y < 480; y++ {
			for x := 0; x < 640; x++ {
				if img.At(x, y) != origin {
					count++
				}
			}
		}
		return count > 100
	case "svg":
		return head("<?xml") && has("viewBox=\"0 0 600 480\"") && has("gnuplot_plot_1") && has("<path") && tail("</svg>")
	case "pdfcairo":
		return head("%PDF-") && has("startxref") && tail("%%EOF") && pdfPlot(b)
	case "epscairo", "postscript":
		return head("%!PS-Adobe") && has("%%BoundingBox:") && has("showpage")
	case "webp":
		return head("RIFF") && int(binary.LittleEndian.Uint32(b[4:])) == len(b)-8 && string(b[8:16]) == "WEBPVP8L" && b[20] == 0x2f && binary.LittleEndian.Uint32(b[21:25])&0xfffffff == 639|(479<<14)
	case "pbm":
		return head("P4\n640 480\n") && len(b) == 38411
	case "canvas":
		return head("<!DOCTYPE HTML") && has("canvas") && tail("</html>")
	case "dumb":
		return head("\f") && has("+---")
	case "emf":
		return has(" EMF") && int(binary.LittleEndian.Uint32(b[48:])) == len(b)
	case "dxf":
		return head("999") && tail("EOF")
	case "fig":
		return head("#FIG")
	case "lua", "tikz":
		return has("tikzpicture") && has("draw")
	case "tkcanvas":
		return head("proc gnuplot")
	case "block":
		return has("█") || has("▄") || has("▀")
	case "cgm":
		return bytes.HasSuffix(b, []byte{0, 64})
	case "context", "pict2e", "pslatex", "pstex", "pstricks", "texdraw":
		return head("%") && has("\\")
	case "xlib":
		return head("G") && tail("E")
	default:
		return has("\x1b")
	}
}

// Cairo stores page geometry in a compressed object stream and drawing
// operators in the page stream. Bound inflation independently of file size.
func pdfPlot(b []byte) bool {
	page, paint := false, false
	for _, part := range bytes.Split(b, []byte("\nstream\n"))[1:] {
		stream, _, ok := bytes.Cut(part, []byte("\nendstream"))
		if !ok {
			continue
		}
		r, err := zlib.NewReader(bytes.NewReader(stream))
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(r, 4<<20))
		_ = r.Close()
		if err != nil {
			continue
		}
		page = page || bytes.Contains(raw, []byte("/MediaBox [ 0 0 "))
		paint = paint || bytes.Contains(raw, []byte(" m ")) && bytes.Contains(raw, []byte(" l "))
		if page && paint {
			return true
		}
	}
	return false
}
