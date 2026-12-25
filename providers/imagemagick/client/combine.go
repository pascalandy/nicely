package client

import (
	"path/filepath"
	"slices"
	"strings"
)

// combining gives the operation of each mode, which magick applies to the whole list of frames.
var combining = map[string][]string{
	"row": {"+append"}, "column": {"-append"}, "stack": {"-evaluate-sequence"}, "flatten": {"-flatten"}, "mosaic": {"-mosaic"},
	"morph": {"-morph"}, "sequence": {"-adjoin"}, "channels": {"-combine"},
}

func combine(r Request) (job, error) {
	mode := r.Flags["mode"]
	operation, ok := combining[mode]
	if !ok {
		return job{}, invalid("mode", "unknown mode")
	}
	if err := checkCombine(r, mode); err != nil {
		return job{}, err
	}
	steps, delay, loop, operator := r.Flags["steps"], r.Flags["delay"], r.Flags["loop"], r.Flags["operator"]
	return r.one(nil, func(_ *session, list []*picture) ([]string, error) {
		moving := slices.Contains([]string{".gif", ".webp"}, strings.ToLower(filepath.Ext(r.Output)))
		switch {
		case mode == "channels":
			if err := sameSize(list); err != nil {
				return nil, err
			}
			if len(list) == 4 {
				operation = []string{"-channel", "RGBA", "-combine"}
			}
		case mode == "stack", mode == "sequence" && moving, mode == "morph" && moving:
			if err := sameFrames(list); err != nil {
				return nil, err
			}
		}
		var words []string
		if delay != "" {
			words = append(words, "-delay", delay)
		}
		if loop != "" {
			words = append(words, "-loop", loop)
		}
		words = slices.Concat(words, arguments(list), operation)
		switch {
		case mode == "morph":
			words = append(words, steps)
		case mode == "stack" && operator == "":
			words = append(words, operators[0])
		case mode == "stack":
			words = append(words, operator)
		}
		return words, nil
	})
}

func checkCombine(r Request, mode string) error {
	steps, delay, loop, operator := r.Flags["steps"], r.Flags["delay"], r.Flags["loop"], r.Flags["operator"]
	switch {
	case len(r.Inputs) < 2:
		return invalid("several", "one image is given")
	case mode == "channels" && len(r.Inputs) != 3 && len(r.Inputs) != 4:
		return invalid("channels", "an image has three or four channels")
	case (steps != "") != (mode == "morph") || steps != "" && !integer(1, 1_000)(steps):
		return invalid("steps", "--steps and the mode morph go together")
	case operator != "" && (mode != "stack" || !oneOf(operators...)(operator)):
		return invalid("operator", "--operator goes with the mode stack")
	case delay+loop != "" && mode != "sequence" && mode != "morph", delay+loop != "" && !strings.EqualFold(filepath.Ext(r.Output), ".gif"):
		return invalid("timing", "only an animated GIF has a delay and a loop")
	case delay != "" && !integer(0, 65_535)(delay), loop != "" && !integer(0, 65_535)(loop):
		return invalid("timing", "the delay or the loop is out of range")
	}
	return nil
}

// sameFrames refuses frames of other sizes, which an animation would cut and a stack would mix over a part only.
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

// sameSize refuses images that magick would compare or mix over a part only.
func sameSize(list []*picture) error {
	for _, p := range list {
		if err := p.single(); err != nil {
			return err
		}
	}
	return sameFrames(list)
}
