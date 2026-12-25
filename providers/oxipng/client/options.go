package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// DefaultMaxRawSize bounds the file and the decoded pixels of one image, in bytes.
const DefaultMaxRawSize = 256 << 20

const (
	maxRawLimit   = 4 << 30
	maxIterations = 1000
)

// Options holds the settings that every command shares.
type Options struct {
	Level, Iterations           int
	Strip, Keep, Interlace      string
	Alpha, Scale16, Fix, Zopfli bool
	MaxRawSize                  int64
}

var (
	chunkName = regexp.MustCompile(`^[A-Za-z]{4}$`)
	// controlled holds the chunks that oxipng refuses to name, and the ones that only work together in an animation.
	controlled = []string{"IHDR", "PLTE", "tRNS", "IDAT", "IEND", "acTL", "fcTL", "fdAT"}
	// display is the list of --strip safe, without the chunks of the animation.
	display = []string{"cICP", "iCCP", "sRGB", "pHYs"}
	// fragile holds the chunks that oxipng can drop on its own, as its help says.
	fragile = []string{"bKGD", "sBIT", "hIST", "caBX", "iDOT"}
)

func number(flags map[string]string, name string, fallback, low, high int64) (int64, error) {
	raw, ok := flags[name]
	if !ok {
		return fallback, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < low || n > high {
		return 0, invalid(name, "--%s takes a whole number from %d to %d", name, low, high)
	}
	return n, nil
}

// ParseOptions checks each value before any work.
func ParseOptions(flags map[string]string) (Options, error) {
	o := Options{
		Strip: flags["strip"], Keep: flags["keep"], Interlace: flags["interlace"],
		Alpha: flags["alpha"] == "true", Scale16: flags["scale16"] == "true",
		Fix: flags["fix"] == "true", Zopfli: flags["zopfli"] == "true",
	}
	level, err := number(flags, "level", 2, 0, 6)
	if err != nil {
		return o, err
	}
	iterations, err := number(flags, "iterations", 15, 1, maxIterations)
	if err != nil {
		return o, err
	}
	if o.MaxRawSize, err = number(flags, "max-raw-size", DefaultMaxRawSize, 1, maxRawLimit); err != nil {
		return o, err
	}
	o.Level, o.Iterations = int(level), int(iterations)
	_, strip := flags["strip"]
	_, keep := flags["keep"]
	_, interlace := flags["interlace"]
	_, iterated := flags["iterations"]
	switch {
	case strip && keep:
		return o, invalid("strip", "--strip and --keep exclude each other")
	case iterated && !o.Zopfli:
		return o, invalid("iterations", "--iterations needs --zopfli")
	case interlace && !slices.Contains([]string{"on", "off", "keep"}, o.Interlace):
		return o, invalid("interlace", "--interlace takes on, off, or keep")
	case strip && o.Strip != "safe" && o.Strip != "all":
		return o, checkChunks("strip", strings.Split(o.Strip, ","))
	case keep:
		return o, checkChunks("keep", slices.DeleteFunc(strings.Split(o.Keep, ","), func(s string) bool { return s == "display" }))
	}
	return o, nil
}

func checkChunks(flag string, names []string) error {
	for _, name := range names {
		if !chunkName.MatchString(name) || slices.Contains(controlled, name) {
			return invalid(flag, "--%s cannot take the chunk name %q", flag, name)
		}
	}
	return nil
}

func (o Options) kept() []string { return strings.Split(o.Keep, ",") }

// allows reports whether a metadata chunk may be in the result.
func (o Options) allows(name string) bool {
	switch {
	case o.Strip == "all":
		return false
	case o.Strip == "safe":
		return slices.Contains(display, name)
	case o.Strip != "":
		return !slices.Contains(strings.Split(o.Strip, ","), name)
	case o.Keep != "":
		return slices.Contains(o.kept(), name) || slices.Contains(o.kept(), "display") && slices.Contains(display, name)
	}
	return true
}

// args gives the flags of oxipng. A call that asks for an interlacing or a repair adds --force.
// Without it, oxipng 10.2.1 exits 0 but skips an interlacing that makes the file larger.
// It also copies a wrong checksum as it is when it cannot make the file smaller.
func (o Options) args() []string {
	list := []string{"--json", "--opt", strconv.Itoa(o.Level), "--max-raw-size", strconv.FormatInt(o.MaxRawSize, 10)}
	for _, pair := range [][2]string{{"--strip", o.Strip}, {"--keep", o.Keep}, {"--interlace", o.Interlace}} {
		if pair[1] != "" {
			list = append(list, pair[0], pair[1])
		}
	}
	if o.Alpha {
		list = append(list, "--alpha")
	}
	if o.Scale16 {
		list = append(list, "--scale16")
	}
	if o.Fix {
		list = append(list, "--fix")
	}
	if o.Zopfli {
		list = append(list, "--zopfli", "--zi", strconv.Itoa(o.Iterations))
	}
	if o.Fix || o.Scale16 || o.Interlace == "on" || o.Interlace == "off" {
		list = append(list, "--force")
	}
	return list
}

// fits refuses the settings that oxipng ignores, or that would drop an animation without a clear request.
func (o Options) fits(path string, p *picture) error {
	if o.Scale16 && p.depth == 16 {
		for _, name := range []string{"bKGD", "sBIT", "hIST"} {
			if slices.Contains(p.metadata, name) && o.Keep != "" && slices.Contains(o.kept(), name) {
				return invalid("depth", "--keep %s of %s keeps the 16 bits that --scale16 removes", name, path)
			}
		}
	}
	if !p.animated || o.Strip == "all" {
		return nil
	}
	if o.Scale16 || o.Interlace == "on" || o.Interlace == "off" {
		return invalid("animated", "%s is animated, and oxipng changes neither its depth nor its interlacing", path)
	}
	if o.Keep != "" && !slices.Contains(o.kept(), "display") {
		return invalid("animated", "%s is animated, and --keep without display would drop its animation", path)
	}
	return nil
}
