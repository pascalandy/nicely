package client

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// forever is the repeat value of a GIF that never stops, and once is the one of a GIF that plays one time.
const (
	forever = 0
	once    = -1
)

const defaultFPS = 20

type limit struct {
	name      string
	low, high float64
	whole     bool
}

// limits holds the range of each number. Its source is sources/gifski-help.txt for the qualities, and
// sources/gifski-images.txt and sources/gifski-video.txt for the others. No frame of a GIF is shorter than 1/50 of a second.
var limits = []limit{
	{"fps", 0.01, 50, false},
	{"fast-forward", 0.01, 1000, false},
	{"quality", 1, 100, true},
	{"motion-quality", 1, 100, true},
	{"lossy-quality", 1, 100, true},
	{"width", 1, 65535, true},
	{"height", 1, 65535, true},
	{"repeat", once, 32767, true},
}

func (l limit) read(value string) (float64, bool) {
	n, err := strconv.ParseFloat(value, 64)
	if err == nil && l.whole {
		_, err = strconv.Atoi(value)
	}
	return n, err == nil && n >= l.low && n <= l.high
}

// settings holds what the GIF must show of the flags.
type settings struct {
	args          []string
	fps, speed    float64
	width, height int
	repeat        int
	color         []byte
}

func (r Request) settings() (settings, error) {
	s := settings{fps: defaultFPS, speed: 1, repeat: forever}
	on := func(name string) bool { return r.Flags[name] == "true" }
	for _, l := range limits {
		value := r.Flags[l.name]
		if value == "" {
			continue
		}
		n, ok := l.read(value)
		if !ok {
			return s, invalid("range", "--%s must be from %v to %v", l.name, l.low, l.high)
		}
		switch l.name {
		case "fps":
			s.fps = n
		case "fast-forward":
			s.speed = n
		case "width":
			s.width = int(n)
		case "height":
			s.height = int(n)
		case "repeat":
			s.repeat = int(n)
		}
		s.args = append(s.args, "--"+l.name+"="+strconv.FormatFloat(n, 'f', -1, 64))
	}
	for _, name := range []string{"fixed-color", "matte"} {
		value := r.Flags[name]
		if value == "" {
			continue
		}
		color, err := hex.DecodeString(strings.TrimPrefix(value, "#"))
		if err != nil || len(color) != 3 {
			return s, invalid("color", "--%s is not a color of 6 hexadecimal digits", name)
		}
		if name == "fixed-color" {
			s.color = color
		}
		s.args = append(s.args, "--"+name+"="+hex.EncodeToString(color))
	}
	if on("fast") && on("extra") {
		return s, invalid("speed", "--fast and --extra exclude each other")
	}
	for _, name := range []string{"fast", "extra", "no-sort", "bounce"} {
		if on(name) {
			s.args = append(s.args, "--"+name)
		}
	}
	if space := r.Flags["y4m-color-override"]; space != "" {
		if !isY4M(r.Inputs[0]) {
			return s, invalid("y4m", "--y4m-color-override applies only to a Y4M video")
		}
		s.args = append(s.args, "--y4m-color-override="+space)
	}
	if r.Video && r.Flags["fps"] != "" && isGIF(r.Inputs[0]) {
		return s, invalid("gif", "--fps does not apply to a GIF, which keeps its own frames")
	}
	return s, nil
}
