package client

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// sampleBytes gives the size of one value of each storage type.
var sampleBytes = map[string]int{"char": 1, "short": 2, "float": 4}

var regionForm = regexp.MustCompile(`^([0-9]+)x([0-9]+)\+([0-9]+)\+([0-9]+)$`)

// stream writes the bare pixel values, row by row, without a header.
func stream(r Request) (job, error) {
	order, storage, region := r.Flags["map"], r.Flags["storage"], r.Flags["region"]
	if order == "" {
		order = "rgb"
	}
	if storage == "" {
		storage = "char"
	}
	switch {
	case !oneOf("rgb", "rgba", "bgr", "bgra", "i")(order):
		return job{}, invalid("map", "unknown order of the channels")
	case sampleBytes[storage] == 0:
		return job{}, invalid("storage", "unknown storage type")
	case region != "" && !regionForm.MatchString(region):
		return job{}, invalid("crop", "--region does not take this value")
	case !strings.EqualFold(filepath.Ext(r.Output), ".raw"):
		return job{}, invalid("raw", "the output is no .raw file")
	}
	return job{read: r.Inputs, files: []File{{Path: r.Output}}, draw: func(s *session, files []File) error {
		p, err := s.load(r.Inputs[0])
		if err != nil {
			return err
		}
		if err := p.single(); err != nil {
			return err
		}
		f := &files[0]
		f.Image, f.Frames = p.frames[0], 1
		args := []string{"stream", "-map", order, "-storage-type", storage}
		if region != "" {
			if f.Width, f.Height, err = inside(region, f.Image); err != nil {
				return err
			}
			args = append(args, "-extract", region)
		}
		f.raw = int64(f.Width) * int64(f.Height) * int64(len(order)) * int64(sampleBytes[storage])
		_, err = s.magick(append(args, p.arg, f.ref)...)
		return err
	}}, nil
}

// inside gives the size of a region. magick writes an empty file for a region outside the image, with exit 0.
func inside(region string, img Image) (width, height int, err error) {
	var n [4]int
	for i, part := range regionForm.FindStringSubmatch(region)[1:] {
		if n[i], err = strconv.Atoi(part); err != nil {
			return 0, 0, invalid("crop", "--region is too large")
		}
	}
	if n[0] < 1 || n[1] < 1 || n[0] > img.Width-n[2] || n[1] > img.Height-n[3] {
		return 0, 0, invalid("crop", "the region is not inside the image")
	}
	return n[0], n[1], nil
}
