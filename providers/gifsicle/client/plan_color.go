package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func optimize(s *session, r Request) (task, error) {
	level, err := r.integer("level", 1, 3, 3)
	if err != nil {
		return task{}, err
	}
	loss, err := r.integer("lossy", 1, 10000, 0)
	if err != nil {
		return task{}, err
	}
	args, err := r.tuning()
	if err != nil {
		return task{}, err
	}
	args = append(args, "--optimize="+strconv.Itoa(level))
	if r.on("keep-empty") {
		args = append(args, "--optimize=keep-empty")
	}
	if loss > 0 {
		args = append(args, "--lossy="+strconv.Itoa(loss))
	}
	if r.on("careful") {
		args = append(args, "--careful")
	}
	t := s.edit(args...)
	t.join = true
	frames, total := len(t.order), 0
	w, h := s.list[0].canvas()
	for _, f := range s.list[0].frames {
		total += f.delay * 10
	}
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Width == w && f.Height == h && f.Frames <= frames && f.DurationMS == total)
	}
	return t, nil
}

func unoptimize(s *session, _ Request) (task, error) {
	t := s.edit()
	t.args = s.sources(0, 1)
	t.check = func(out *picture, f Facts, _ measured) error {
		w, h := out.canvas()
		for _, one := range out.frames {
			if one.width != w || one.height != h {
				return errPromise
			}
		}
		return promise(f.Frames == len(t.order))
	}
	return t, nil
}

var (
	dither   = regexp.MustCompile(`^(none|floyd-steinberg|atkinson|ro64|o3|o4|o8|ordered|(halftone|squarehalftone|diagonal)(,[0-9]{1,3}){0,2})$`)
	positive = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,6})?$`)
)

// tuning reads the flags that decide how colors are matched.
func (r Request) tuning() ([]string, error) {
	var args []string
	if text := r.Flags["dither"]; text != "" {
		if !dither.MatchString(text) {
			return nil, invalid("dither", "%q is no dithering method", text)
		}
		if text == "none" {
			args = append(args, "--no-dither")
		} else {
			args = append(args, "--dither="+text)
		}
	}
	if text := r.Flags["gamma"]; text != "" {
		n, _ := strconv.ParseFloat(text, 64)
		if text != "srgb" && text != "oklab" && (!positive.MatchString(text) || n <= 0) {
			return nil, invalid("gamma", "%q is no gamma", text)
		}
		args = append(args, "--gamma="+text)
	}
	return args, nil
}

func reduce(s *session, r Request) (task, error) {
	count, err := r.integer("count", 2, 256, 256)
	if err != nil {
		return task{}, err
	}
	args, err := r.tuning()
	if err != nil {
		return task{}, err
	}
	if method := r.Flags["method"]; method != "" {
		args = append(args, "--color-method="+method)
	}
	t := s.edit(append(args, "--colors="+strconv.Itoa(count))...)
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Frames == len(t.order) && f.Colors <= count)
	}
	return t, nil
}

// fixed holds the palettes that gifsicle knows by name, each with the test of its colors.
var fixed = map[string]func(rgb) bool{
	"web":  func(c rgb) bool { return c[0]%51 == 0 && c[1]%51 == 0 && c[2]%51 == 0 },
	"gray": func(c rgb) bool { return c[0] == c[1] && c[1] == c[2] },
	"bw":   func(c rgb) bool { return c == rgb{} || c == rgb{255, 255, 255} },
}

func palette(s *session, r Request) (task, error) {
	kind, path := r.Flags["palette"], r.Flags["from"]
	if (kind == "") == (path == "") {
		return task{}, invalid("palette", "palette needs --palette or --from")
	}
	args, err := r.tuning()
	if err != nil {
		return task{}, err
	}
	count, err := r.integer("count", 2, 256, 0)
	if err != nil {
		return task{}, err
	}
	allowed := fixed[kind]
	var read []string
	if path != "" {
		table, copied, err := s.colormap(path)
		if err != nil {
			return task{}, err
		}
		kind, read = copied, []string{path}
		allowed = func(c rgb) bool { return slices.Contains(table, c) }
	} else if allowed == nil {
		return task{}, invalid("palette", "%q is no palette", kind)
	}
	option := "--use-colormap="
	if r.on("exact") {
		option = "--use-exact-colormap="
	}
	args = append(args, option+kind)
	if count > 0 {
		args = append(args, "--colors="+strconv.Itoa(count))
	}
	t := s.edit(args...)
	t.read = read
	t.check = func(_ *picture, f Facts, m measured) error {
		for p := range m.colors {
			if !allowed(rgb{byte(p >> 16), byte(p >> 8), byte(p)}) {
				return errPromise
			}
		}
		return promise(f.Frames == len(t.order) && (count == 0 || f.Colors <= count))
	}
	return t, nil
}

// colormap reads the colors of a GIF or of a text file. gifsicle skips a wrong line of the text in silence.
func (s *session) colormap(path string) ([]rgb, string, error) {
	raw, copied, err := s.read(path, "colormap")
	if err != nil {
		return nil, "", err
	}
	if strings.HasPrefix(string(raw), "GIF8") {
		p, err := parse(raw)
		if err != nil {
			return nil, "", &ImageError{path}
		}
		if p.table == nil {
			return nil, "", invalid("colormap", "%s has no shared color table", path)
		}
		return p.table, copied, nil
	}
	var table []rgb
	for line := range strings.Lines(string(raw)) {
		text, _, _ := strings.Cut(line, ";")
		words := strings.Fields(text)
		if len(words) == 0 {
			continue
		}
		c, err := color(strings.Join(words, ","))
		if err != nil || len(words) == 1 && words[0][0] != '#' {
			return nil, "", invalid("colormap", "%s holds a line that is no color", path)
		}
		table = append(table, c)
	}
	if len(table) < 1 || len(table) > 256 {
		return nil, "", invalid("colormap", "%s must hold 1 to 256 colors", path)
	}
	return table, copied, nil
}

func recolor(s *session, r Request) (task, error) {
	swap := map[paint]paint{}
	var args []string
	for _, pair := range r.Lists["change"] {
		left, right, _ := strings.Cut(pair, "=")
		from, err := color(left)
		if err != nil {
			return task{}, err
		}
		to, err := color(right)
		if err != nil {
			return task{}, err
		}
		if !s.list[0].holds(from) {
			return task{}, &ColorError{Path: s.names[0], Color: left}
		}
		if _, twice := swap[opaque(from)]; twice {
			return task{}, invalid("change", "the color %s is changed twice", from)
		}
		swap[opaque(from)] = opaque(to)
		args = append(args, "--change-color", from.String(), to.String())
	}
	if len(args) == 0 {
		return task{}, invalid("change", "recolor needs --change")
	}
	t := s.edit(args...)
	t.view.color = func(p paint) paint {
		if to, ok := swap[p]; ok {
			return to
		}
		return p
	}
	t.check = func(_ *picture, f Facts, _ measured) error { return promise(f.Frames == len(t.order)) }
	return t, nil
}

// remap gives each slot of the shared color table another color.
func remap(s *session, r Request) (task, error) {
	path, old := r.Flags["from"], s.list[0].table
	table, copied, err := s.colormap(path)
	if err != nil {
		return task{}, err
	}
	if len(table) != len(old) || slices.ContainsFunc(s.list[0].frames, func(f frame) bool { return f.table != nil }) {
		return task{}, invalid("slots", "the GIF must have one shared color table, with as many colors as %s: %d", path, len(table))
	}
	swap := map[paint]paint{}
	clear := false
	for i, c := range old {
		to, twice := swap[opaque(c)]
		clear = clear || twice && to != opaque(table[i])
		swap[opaque(c)] = opaque(table[i])
	}
	// gifsicle takes the new table from a shell command. This one only prints the checked copy, by full path because PATH may hold only gifsicle.
	t := s.edit("--transform-colormap=/bin/cat '" + strings.ReplaceAll(copied, "'", `'\''`) + "'")
	t.read = []string{path}
	t.view.color = func(p paint) paint {
		if to, ok := swap[p]; ok {
			return to
		}
		return p
	}
	if clear {
		// One color stood in two slots, and now has two colors, so the shown pixels cannot be told from the old ones.
		t.order = nil
	}
	frames := len(s.list[0].frames)
	t.check = func(_ *picture, f Facts, m measured) error {
		for p := range m.colors {
			if !slices.ContainsFunc(table, func(c rgb) bool { return opaque(c) == p }) {
				return errPromise
			}
		}
		return promise(f.Frames == frames)
	}
	return t, nil
}

// one reads --color, or gives nil for --off.
func (r Request) one(s *session) (*rgb, error) {
	text := r.Flags["color"]
	if (text == "") == !r.on("off") {
		return nil, invalid("one", "give --color or --off")
	}
	if text == "" {
		return nil, nil
	}
	c, err := color(text)
	if err != nil {
		return nil, err
	}
	if !s.list[0].holds(c) {
		return nil, &ColorError{Path: s.names[0], Color: text}
	}
	return &c, nil
}

func transparent(s *session, r Request) (task, error) {
	c, err := r.one(s)
	if err != nil {
		return task{}, err
	}
	option := "--no-transparent"
	if c != nil {
		option = "--transparent=" + c.String()
	}
	t := s.edit(option)
	frames := len(t.order)
	t.order = nil
	t.check = func(out *picture, f Facts, _ measured) error {
		marked := slices.ContainsFunc(out.frames, func(f frame) bool { return f.transparent >= 0 })
		return promise(f.Frames == frames && marked == (c != nil))
	}
	return t, nil
}

func background(s *session, r Request) (task, error) {
	c, err := r.one(s)
	if err != nil {
		return task{}, err
	}
	option := "--no-background"
	if c != nil {
		option = "--background=" + c.String()
	}
	t := s.edit(option)
	t.check = func(out *picture, f Facts, _ measured) error {
		if c == nil {
			return promise(f.Background <= 0)
		}
		return promise(out.background < len(out.table) && out.table[out.background] == *c)
	}
	return t, nil
}

func interlace(s *session, r Request) (task, error) {
	option, want := "--interlace", len(s.list[0].frames)
	if r.on("off") {
		option, want = "--no-interlace", 0
	}
	t := s.edit(option)
	t.check = func(_ *picture, f Facts, _ measured) error {
		return promise(f.Frames == len(t.order) && f.InterlacedFrames == want)
	}
	return t, nil
}
