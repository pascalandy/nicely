package client

import (
	"bufio"
	"errors"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Box struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

var Stages = []string{"Reading", "XML Parsing", "SVG Parsing", "Rendering", "Saving"}

func (r *Result) parse(verb, text string) error {
	if !utf8.ValidString(text) {
		return errReply
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	switch verb {
	case "fonts":
		if len(lines) < 5 {
			return errReply
		}
		for i, key := range []string{"serif", "sans-serif", "cursive", "fantasy", "monospace"} {
			if !strings.HasPrefix(lines[i], key+": ") || len(lines[i]) <= len(key)+2 {
				return errReply
			}
		}
		for _, face := range lines[5:] {
			if !strings.Contains(face, ": '") || strings.Count(face, ",") < 4 {
				return errReply
			}
		}
		r.Fonts = lines
	case "profile":
		if len(lines) != len(Stages) {
			return errReply
		}
		for i, name := range Stages {
			v, ok := strings.CutPrefix(lines[i], name+": ")
			if !ok || !strings.HasSuffix(v, "ms") {
				return errReply
			}
			n, err := strconv.ParseFloat(strings.TrimSuffix(v, "ms"), 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return errReply
			}
			r.Times = append(r.Times, n)
		}
	case "bounds", "objects":
		if verb == "bounds" && len(lines) != 1 {
			return errReply
		}
		for _, line := range lines {
			parts := strings.Split(line, ",")
			var b Box
			if verb == "objects" && len(parts) > 4 {
				b.ID = strings.Join(parts[:len(parts)-4], ",")
				parts = parts[len(parts)-4:]
			}
			if len(parts) != 4 || verb == "objects" && b.ID == "" {
				return errReply
			}
			for i, ptr := range []*float64{&b.X, &b.Y, &b.Width, &b.Height} {
				n, err := strconv.ParseFloat(parts[i], 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || i >= 2 && n < 0 {
					return errReply
				}
				*ptr = n
			}
			r.Boxes = append(r.Boxes, b)
		}
	default:
		if text != "" {
			return errReply
		}
	}
	return nil
}

func (r *Result) decode(src io.Reader, flags map[string]string) error {
	br := bufio.NewReader(src)
	img, err := png.Decode(br)
	if err != nil {
		return err
	}
	if _, err = br.ReadByte(); !errors.Is(err, io.EOF) {
		return errReply
	}
	r.Width, r.Height = img.Bounds().Dx(), img.Bounds().Dy()
	for key, n := range map[string]int{"width": r.Width, "height": r.Height} {
		if v := flags[key]; v != "" {
			want, _ := strconv.Atoi(v)
			if want != n {
				return errReply
			}
		}
	}
	for y := range r.Height {
		for x := range r.Width {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				r.Visible++
			}
		}
	}
	return nil
}
