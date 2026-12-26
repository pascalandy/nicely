package client

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	geometry = regexp.MustCompile(`^([0-9]{1,5}|_)?(?:x([0-9]{1,5}|_)?)?([%!^<>]{0,4})$`)
	factor   = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,6})?$`)
	area     = regexp.MustCompile(`^([0-9]{1,5}),([0-9]{1,5})(?:\+(-?[0-9]{1,5})x(-?[0-9]{1,5})|-([0-9]{1,5}),([0-9]{1,5}))$`)
)

func atoi(text string) int {
	n, _ := strconv.Atoi(text)
	return n
}

// resize makes one of the ways of gifsicle to give a size. limit is the largest canvas that it can give.
func resize(s *session, r Request) (task, error) {
	w, h := s.list[0].canvas()
	var ways [][]string
	limit := [2]float64{}
	check := func(Facts) bool { return true }
	// scaled bounds a size that keeps the proportions. A side of 0 is free, and shrink never makes the picture larger.
	scaled := func(x, y int, grow, shrink bool) {
		a, b := float64(x)/float64(w), float64(y)/float64(h)
		f := math.Min(a, b)
		if x == 0 || y == 0 || grow {
			f = math.Max(a, b)
		}
		if shrink {
			f = math.Min(f, 1)
		}
		limit = [2]float64{f*float64(w) + 1, f*float64(h) + 1}
	}
	if r.Flags["width"] != "" || r.Flags["height"] != "" {
		x, err := r.integer("width", 1, 65535, 0)
		if err != nil {
			return task{}, err
		}
		y, err := r.integer("height", 1, 65535, 0)
		if err != nil {
			return task{}, err
		}
		scaled(x, y, false, false)
		option := "--resize=" + side(x) + "x" + side(y)
		switch {
		case x > 0 && y > 0:
			limit = [2]float64{float64(x), float64(y)}
		case x > 0:
			option = "--resize-width=" + side(x)
		default:
			option = "--resize-height=" + side(y)
		}
		ways = append(ways, []string{option})
		check = func(f Facts) bool { return (x == 0 || f.Width == x) && (y == 0 || f.Height == y) }
	}
	for _, name := range []string{"fit", "touch"} {
		if text := r.Flags[name]; text != "" {
			x, y, err := box(name, text, true)
			if err != nil {
				return task{}, err
			}
			scaled(x, y, false, name == "fit")
			ways = append(ways, []string{"--resize-" + name + "=" + side(x) + "x" + side(y)})
			check = func(f Facts) bool {
				inside := (x == 0 || f.Width <= x) && (y == 0 || f.Height <= y)
				return inside && (name == "fit" || f.Width == x || f.Height == y)
			}
		}
	}
	if text := r.Flags["geometry"]; text != "" {
		m := geometry.FindStringSubmatch(text)
		if m == nil || atoi(m[1])+atoi(m[2]) == 0 {
			return task{}, invalid("geometry", "%q is no geometry", text)
		}
		x, y := atoi(m[1]), atoi(m[2])
		if strings.Contains(m[3], "%") {
			// One number counts for both sides.
			if x == 0 || y == 0 {
				x, y = max(x, y), max(x, y)
			}
			x, y = (x*w+99)/100, (y*h+99)/100
		}
		// The free form can grow to either side, so its bound is the larger one.
		scaled(x, y, true, strings.Contains(m[3], ">"))
		if strings.Contains(m[3], "!") && x > 0 && y > 0 {
			limit = [2]float64{float64(x), float64(y)}
		}
		ways = append(ways, []string{"--resize-geometry=" + text})
	}
	if text := r.Flags["scale"]; text != "" {
		a, b, two := strings.Cut(text, "x")
		if !two {
			b = a
		}
		fx, _ := strconv.ParseFloat(a, 64)
		fy, _ := strconv.ParseFloat(b, 64)
		if !factor.MatchString(a) || !factor.MatchString(b) || fx <= 0 || fy <= 0 {
			return task{}, invalid("scale", "%q is no scale", text)
		}
		limit = [2]float64{fx*float64(w) + 1, fy*float64(h) + 1}
		ways = append(ways, []string{"--scale=" + text})
		check = func(f Facts) bool {
			return math.Abs(float64(f.Width)-math.Max(1, fx*float64(w))) <= 1 && math.Abs(float64(f.Height)-math.Max(1, fy*float64(h))) <= 1
		}
	}
	if len(ways) != 1 {
		return task{}, invalid("resize", "resize needs exactly one way to give the size")
	}
	if limit[0] > 65536 || limit[1] > 65536 || !fits(int(limit[0]), int(limit[1]), len(s.list[0].frames)) {
		return task{}, &LargeError{s.names[0]}
	}
	args := ways[0]
	if method := r.Flags["method"]; method != "" {
		args = append(args, "--resize-method="+method)
	}
	colors, err := r.integer("max-colors", 2, 256, 0)
	if err != nil {
		return task{}, err
	}
	if colors > 0 {
		args = append(args, "--resize-colors="+strconv.Itoa(colors))
	}
	t := s.edit(args...)
	t.order = nil
	frames := len(s.list[0].frames)
	t.check = func(_ *picture, f Facts, _ measured) error { return promise(f.Frames == frames && check(f)) }
	return t, nil
}

func side(n int) string {
	if n == 0 {
		return "_"
	}
	return strconv.Itoa(n)
}

// sized expects a canvas of the view and every frame of the source.
func (t *task) sized() {
	w, h, frames := t.view.width, t.view.height, len(t.order)
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Width == w && f.Height == h && f.Frames == frames)
	}
}

func crop(s *session, r Request) (task, error) {
	w, h := s.list[0].canvas()
	text, borders := r.Flags["area"], r.on("transparent-borders")
	if text == "" && !borders {
		return task{}, invalid("crop", "crop needs --area or --transparent-borders")
	}
	var args []string
	x, y, right, bottom := 0, 0, w, h
	if text != "" {
		m := area.FindStringSubmatch(text)
		if m == nil {
			return task{}, invalid("area", "%q is no area", text)
		}
		x, y = atoi(m[1]), atoi(m[2])
		if m[5] != "" {
			right, bottom = atoi(m[5]), atoi(m[6])
		} else {
			// A size of zero or less counts from the far edge.
			if n := atoi(m[3]); n > 0 {
				right = x + n
			} else {
				right = w + n
			}
			if n := atoi(m[4]); n > 0 {
				bottom = y + n
			} else {
				bottom = h + n
			}
		}
		if right > w || bottom > h || right <= x || bottom <= y {
			return task{}, invalid("area", "the area %q is not inside the %dx%d picture", text, w, h)
		}
		args = append(args, "--crop="+strconv.Itoa(x)+","+strconv.Itoa(y)+"+"+strconv.Itoa(right-x)+"x"+strconv.Itoa(bottom-y))
	}
	if borders {
		args = append(args, "--crop-transparency")
	}
	t := s.edit(args...)
	t.view = view{width: right - x, height: bottom - y, from: func(a, b int) (int, int) { return a + x, b + y }}
	t.sized()
	if borders {
		// gifsicle finds the borders, so only the bound of the size is known.
		frames, wide, high := len(t.order), right-x, bottom-y
		t.order = nil
		t.check = func(_ *picture, f Facts, _ measured) error {
			return promise(f.Frames == frames && f.Width <= wide && f.Height <= high)
		}
	}
	return t, nil
}

func rotate(s *session, r Request) (task, error) {
	w, h := s.list[0].canvas()
	t := s.edit("--rotate-" + r.Flags["degrees"])
	switch r.Flags["degrees"] {
	case "90":
		t.view = view{width: h, height: w, from: func(x, y int) (int, int) { return y, h - 1 - x }}
	case "180":
		t.view = view{width: w, height: h, from: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }}
	case "270":
		t.view = view{width: h, height: w, from: func(x, y int) (int, int) { return w - 1 - y, x }}
	default:
		return t, invalid("rotate", "--degrees must be 90, 180, or 270")
	}
	t.sized()
	return t, nil
}

func flip(s *session, r Request) (task, error) {
	w, h := s.list[0].canvas()
	across, down := r.on("horizontal"), r.on("vertical")
	var args []string
	if across {
		args = append(args, "--flip-horizontal")
	}
	if down {
		args = append(args, "--flip-vertical")
	}
	if len(args) == 2 {
		// Both mirrors are a half turn. gifsicle warns about a second flip.
		args = []string{"--rotate-180"}
	}
	if len(args) == 0 {
		return task{}, invalid("flip", "flip needs --horizontal or --vertical")
	}
	t := s.edit(args...)
	t.view = view{width: w, height: h, from: func(x, y int) (int, int) {
		if across {
			x = w - 1 - x
		}
		if down {
			y = h - 1 - y
		}
		return x, y
	}}
	t.sized()
	return t, nil
}

func screen(s *session, r Request) (task, error) {
	text := r.Flags["size"]
	if (text == "") == !r.on("fit") {
		return task{}, invalid("screen", "screen needs --size or --fit")
	}
	frames := s.list[0].frames
	if text == "" {
		t := s.edit("--no-logical-screen")
		for _, f := range frames {
			t.view.width, t.view.height = max(t.view.width, f.left+f.width), max(t.view.height, f.top+f.height)
		}
		if !fits(t.view.width, t.view.height, len(frames)) {
			return t, &LargeError{s.names[0]}
		}
		t.sized()
		return t, nil
	}
	x, y, err := box("size", text, false)
	if err != nil {
		return task{}, err
	}
	// gifsicle keeps the screen at the first frame with a warning, and a smaller screen would cut the others.
	for _, f := range frames {
		if f.left+f.width > x || f.top+f.height > y {
			return task{}, invalid("smaller", "a screen of %dx%d does not hold every frame", x, y)
		}
	}
	if !fits(x, y, len(frames)) {
		return task{}, &LargeError{s.names[0]}
	}
	t := s.edit("--logical-screen=" + text)
	t.view = view{width: x, height: y}
	t.sized()
	return t, nil
}

var point = regexp.MustCompile(`^([0-9]{1,5}),([0-9]{1,5})$`)

func position(s *session, r Request) (task, error) {
	m := point.FindStringSubmatch(r.Flags["at"])
	if m == nil {
		return task{}, invalid("point", "%q is no position", r.Flags["at"])
	}
	x, y := atoi(m[1]), atoi(m[2])
	w, h := s.list[0].canvas()
	if x+w > 65535 || y+h > 65535 || !fits(x+w, y+h, len(s.list[0].frames)) {
		return task{}, &LargeError{s.names[0]}
	}
	// The screen grows from the frames, so the free space around them goes away.
	t := s.edit("--no-logical-screen", "--position="+m[1]+","+m[2])
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Left == x+s.list[0].frames[0].left && f.Top == y+s.list[0].frames[0].top || f.Left == x && f.Top == y)
	}
	t.order = nil
	return t, nil
}
