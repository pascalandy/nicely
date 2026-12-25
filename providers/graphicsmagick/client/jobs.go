package client

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// job is one checked call: the files to read, the files to write, and the gm calls that draw their exact pixels.
type job struct {
	read  []string
	files []File
	draw  func(*session, []File) error
}

var plans = map[string]func(Request) (job, error){
	"convert": convert, "combine": combine, "difference": difference, "composite": composite, "montage": montage,
	"mogrify": mogrify, "batch": batch, "conjure": conjure,
}

func target(path string, encode []string) (File, error) {
	format, err := outputFormat(path)
	return File{Path: path, format: format, encode: encode}, err
}

// one builds a job with one output, whose arguments come from the decoded inputs.
func (r Request) one(encode []string, args func(*session, []*picture) ([]string, error)) (job, error) {
	f, err := target(r.Output, encode)
	if err != nil {
		return job{}, err
	}
	return job{read: r.Inputs, files: []File{f}, draw: func(s *session, files []File) error {
		list, err := s.loadAll(r.Inputs)
		if err != nil {
			return err
		}
		words, err := args(s, list)
		if err != nil {
			return err
		}
		_, err = s.gm(append(words, "MIFF:"+files[0].ref)...)
		return err
	}}, nil
}

func arguments(list []*picture) []string {
	words := make([]string, len(list))
	for i, p := range list {
		words[i] = p.arg
	}
	return words
}

func convert(r Request) (job, error) {
	pixels, file, err := pick(transforms, r.Flags)
	if err != nil {
		return job{}, err
	}
	if err := checkPairs(r.Flags); err != nil {
		return job{}, err
	}
	frame := r.Flags["frame"]
	if frame != "" && !integer(0, 1_000_000)(frame) {
		return job{}, invalid("frame", "--frame is no frame number")
	}
	return r.one(file, func(_ *session, list []*picture) ([]string, error) {
		source := list[0].arg
		if frame != "" {
			if n, _ := strconv.Atoi(frame); n >= len(list[0].frames) {
				return nil, invalid("frame", "the image has %d frames", len(list[0].frames))
			}
			source += "[" + frame + "]"
		}
		return append([]string{"convert", source}, pixels...), nil
	})
}

// combining gives the operation of each mode, which gm applies to the whole list of frames.
var combining = map[string]string{
	"row": "+append", "column": "-append", "average": "-average", "flatten": "-flatten", "mosaic": "-mosaic", "morph": "-morph", "sequence": "-adjoin",
}

func combine(r Request) (job, error) {
	mode := r.Flags["mode"]
	operation, ok := combining[mode]
	if !ok {
		return job{}, invalid("mode", "unknown mode")
	}
	steps, delay, loop := r.Flags["steps"], r.Flags["delay"], r.Flags["loop"]
	switch {
	case len(r.Inputs) < 2:
		return job{}, invalid("several", "one image is given")
	case steps != "" && mode != "morph" || steps == "" && mode == "morph" || steps != "" && !integer(1, 1_000)(steps):
		return job{}, invalid("steps", "--steps and the mode morph go together")
	case delay+loop != "" && mode != "sequence" && mode != "morph", delay+loop != "" && !strings.EqualFold(filepath.Ext(r.Output), ".gif"):
		return job{}, invalid("timing", "only an animated GIF has a delay and a loop")
	case delay != "" && !integer(0, 65_535)(delay), loop != "" && !integer(0, 65_535)(loop):
		return job{}, invalid("timing", "the delay or the loop is out of range")
	}
	return r.one(nil, func(_ *session, list []*picture) ([]string, error) {
		if mode == "average" || mode == "sequence" && strings.EqualFold(filepath.Ext(r.Output), ".gif") {
			if err := sameFrames(list); err != nil {
				return nil, err
			}
		}
		words := []string{"convert"}
		if delay != "" {
			words = append(words, "-delay", delay)
		}
		if loop != "" {
			words = append(words, "-loop", loop)
		}
		words = append(append(words, arguments(list)...), operation)
		if steps != "" {
			words = append(words, steps)
		}
		return words, nil
	})
}

// sameFrames refuses frames of other sizes, which an animation would cut and an average cannot mix.
func sameFrames(list []*picture) error {
	for _, p := range list {
		for _, frame := range p.frames {
			if frame.Width != list[0].frames[0].Width || frame.Height != list[0].frames[0].Height {
				return &SizeError{}
			}
		}
	}
	return nil
}

// sameSize refuses images that gm would compare or mix over their common corner only.
func sameSize(list []*picture) error {
	for _, p := range list {
		if err := p.single(); err != nil {
			return err
		}
	}
	return sameFrames(list)
}

var highlights = []option{
	{name: "highlight-style", args: []string{"-highlight-style"}, check: oneOf("Assign", "Threshold", "Tint", "XOR"), hint: "style"},
	{name: "highlight-color", args: []string{"-highlight-color"}, check: colorForm.MatchString, hint: "color"},
}

func difference(r Request) (job, error) {
	words, _, err := pick(highlights, r.Flags)
	if err != nil {
		return job{}, err
	}
	return r.one(nil, func(_ *session, list []*picture) ([]string, error) {
		if err := sameSize(list); err != nil {
			return nil, err
		}
		return append(append([]string{"compare"}, words...), list[0].arg, list[1].arg, "-file"), nil
	})
}

var composing = []option{
	{name: "compose", args: []string{"-compose"}, check: oneOf(composes...), hint: "compose"},
	{name: "gravity", args: []string{"-gravity"}, check: oneOf(gravities...), hint: "gravity"},
	{name: "offset", args: []string{"-geometry"}, check: sides(offsetForm, 0, maxSide), hint: "offset"},
	{name: "dissolve", args: []string{"-dissolve"}, check: integer(0, 100), hint: "dissolve"},
	{name: "tile", args: []string{"-tile"}},
}

func composite(r Request) (job, error) {
	words, _, err := pick(composing, r.Flags)
	if err != nil {
		return job{}, err
	}
	if mask := r.Flags["mask"]; mask != "" {
		r.Inputs = append(slices.Clone(r.Inputs), mask)
	}
	return r.one(nil, func(_ *session, list []*picture) ([]string, error) {
		for _, p := range list {
			if err := p.single(); err != nil {
				return nil, err
			}
		}
		if len(list) == 3 {
			if err := sameSize(list[1:]); err != nil {
				return nil, err
			}
		}
		return append(append([]string{"composite"}, words...), arguments(list)...), nil
	})
}

var laying = []option{
	{name: "tile", args: []string{"-tile"}, check: sides(boxForm, 1, 1_000), hint: "tile"},
	{name: "geometry", args: []string{"-geometry"}, check: sides(areaForm, 1, maxSide), hint: "geometry"},
	{name: "background", args: []string{"-background"}, check: colorForm.MatchString, hint: "color"},
	{name: "arrangement", args: []string{"-mode"}, check: oneOf(modes...), hint: "arrangement"},
}

func montage(r Request) (job, error) {
	words, _, err := pick(laying, r.Flags)
	if err != nil {
		return job{}, err
	}
	return r.one(nil, func(s *session, list []*picture) ([]string, error) {
		first, err := s.unlabeled()
		if err != nil {
			return nil, err
		}
		return slices.Concat([]string{"montage"}, first, words, arguments(list)), nil
	})
}

// mogrify changes many images in one gm process. gm works on the private copies, never on the files of the caller.
func mogrify(r Request) (job, error) {
	pixels, encode, err := pick(transforms, r.Flags)
	if err != nil {
		return job{}, err
	}
	if err := checkPairs(r.Flags); err != nil {
		return job{}, err
	}
	dir, inPlace, format := r.Flags["output-dir"], r.Flags["in-place"] == "true", r.Flags["format"]
	if (dir != "") == inPlace || inPlace && format != "" {
		return job{}, invalid("place", "--output-dir and --in-place exclude each other")
	}
	j := job{read: r.Inputs}
	for _, path := range r.Inputs {
		out := path
		if !inPlace {
			out = strings.TrimSuffix(dir, "/") + "/" + filepath.Base(path)
			if format != "" {
				out = strings.TrimSuffix(out, filepath.Ext(out)) + "." + format
			}
		}
		f, err := target(out, encode)
		if err != nil {
			return job{}, err
		}
		j.files = append(j.files, f)
	}
	j.draw = func(s *session, files []File) error {
		list, err := s.loadAll(r.Inputs)
		if err != nil {
			return err
		}
		for i, p := range list {
			// gm names each result after its source, with the new extension.
			files[i].ref = strings.TrimSuffix(p.path, filepath.Ext(p.path)) + ".miff"
		}
		_, err = s.gm(append(append([]string{"mogrify", "-format", "miff"}, pixels...), arguments(list)...)...)
		return err
	}
	return j, nil
}
