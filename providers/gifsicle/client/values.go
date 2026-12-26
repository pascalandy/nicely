package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxFrames bounds a selection, because each frame is one argument of gifsicle.
const maxFrames = 10_000

// integer reads one flag in its range, or gives fallback when the caller did not set it.
func (r Request) integer(name string, low, high, fallback int) (int, error) {
	text, ok := r.Flags[name]
	if !ok {
		return fallback, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < low || n > high {
		return 0, invalid("range", "--%s must be from %d to %d", name, low, high)
	}
	return n, nil
}

var (
	oneFrame = regexp.MustCompile(`^-?[0-9]+$`)
	frameRun = regexp.MustCompile(`^(-?[0-9]+)-(-?[0-9]+)?$`)
	// A name that a selection and a file name can hold. It starts with a letter, so it is no number.
	frameName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]{0,63}$`)
)

// selection resolves a list such as 0,2-4,-1 or a frame name to the numbers of the frames, in order.
func (s *session) selection(text string) ([]int, error) {
	p, all := s.list[0], []int{}
	count := len(p.frames)
	number := func(text string) (int, error) {
		n, err := strconv.Atoi(text)
		if err == nil && n < 0 {
			n += count
		}
		if err != nil || n < 0 || n >= count {
			return 0, &FrameError{Path: s.names[0], Frame: text, Count: count}
		}
		return n, nil
	}
	for part := range strings.SplitSeq(text, ",") {
		if oneFrame.MatchString(part) {
			n, err := number(part)
			if err != nil {
				return nil, err
			}
			all = append(all, n)
			continue
		}
		run := frameRun.FindStringSubmatch(part)
		if run == nil {
			n := slices.IndexFunc(p.frames, func(f frame) bool { return part != "" && f.name == part })
			if n < 0 && !frameName.MatchString(part) {
				return nil, invalid("frames", "%q is no selection of frames", part)
			}
			if n < 0 {
				return nil, &FrameError{Path: s.names[0], Frame: part, Count: count}
			}
			all = append(all, n)
			continue
		}
		if run[2] == "" {
			run[2] = "-1"
		}
		from, err := number(run[1])
		if err != nil {
			return nil, err
		}
		to, err := number(run[2])
		if err != nil {
			return nil, err
		}
		step := 1
		if to < from {
			step = -1
		}
		for n := from; ; n += step {
			all = append(all, n)
			if n == to {
				break
			}
		}
		if len(all) > maxFrames {
			break
		}
	}
	if len(all) > maxFrames {
		return nil, invalid("frames", "a selection holds at most %d frames", maxFrames)
	}
	return all, nil
}

var (
	hexColor = regexp.MustCompile(`^#?([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6})$`)
	rgbColor = regexp.MustCompile(`^([0-9]{1,3})[,/]([0-9]{1,3})[,/]([0-9]{1,3})$`)
)

// color reads #RGB, #RRGGBB, or red,green,blue.
func color(text string) (rgb, error) {
	var c rgb
	if m := hexColor.FindStringSubmatch(text); m != nil {
		digits := m[1]
		if len(digits) == 3 {
			digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
		}
		for i := range c {
			n, _ := strconv.ParseUint(digits[2*i:2*i+2], 16, 8)
			c[i] = byte(n)
		}
		return c, nil
	}
	if m := rgbColor.FindStringSubmatch(text); m != nil {
		for i := range c {
			n, _ := strconv.Atoi(m[i+1])
			if n > 255 {
				return c, invalid("color", "%q is no color", text)
			}
			c[i] = byte(n)
		}
		return c, nil
	}
	return c, invalid("color", "%q is no color", text)
}

func (c rgb) String() string {
	const digits = "0123456789ABCDEF"
	b := []byte{'#'}
	for _, v := range c {
		b = append(b, digits[v>>4], digits[v&15])
	}
	return string(b)
}

// holds reports whether a color table of the GIF has the color.
func (p *picture) holds(c rgb) bool {
	return slices.Contains(p.table, c) || slices.ContainsFunc(p.frames, func(f frame) bool { return slices.Contains(f.table, c) })
}

// box reads WIDTHxHEIGHT. With open, a side can be _, which gives 0.
func box(name, text string, open bool) (int, int, error) {
	left, right, ok := strings.Cut(text, "x")
	side := func(text string) int {
		if open && text == "_" {
			return 0
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 65535 {
			return -1
		}
		return n
	}
	w, h := side(left), side(right)
	if !ok || w < 0 || h < 0 || w+h == 0 {
		return 0, 0, invalid("size", "--%s must be WIDTHxHEIGHT, with sides from 1 to 65535", name)
	}
	return w, h, nil
}
