package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// option is one setting or operation of magick. args come before the value, and check is nil for a switch.
// unit follows the number of a flag. A script writes the unit itself.
type option struct {
	name   string
	args   []string
	check  func(string) bool
	hint   string
	unit   string
	encode bool
}

const (
	// maxSide keeps a typing error from filling the memory.
	maxSide    = 32_768
	maxPercent = 1_000
)

var (
	resizeForm   = regexp.MustCompile(`^([0-9]+)?(?:x([0-9]*))?[!<>^]?$|^([0-9]+)(?:x([0-9]+))?%$`)
	boxForm      = regexp.MustCompile(`^([0-9]+)x([0-9]+)$`)
	areaForm     = regexp.MustCompile(`^([0-9]+)x([0-9]+)(?:[+-]([0-9]+)[+-]([0-9]+))?$`)
	offsetForm   = regexp.MustCompile(`^[+-]([0-9]+)[+-]([0-9]+)$`)
	sigmaForm    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)x([0-9]+(?:\.[0-9]+)?)$`)
	contrastForm = regexp.MustCompile(`^(-?[0-9]+)x(-?[0-9]+)$`)
	levelForm    = regexp.MustCompile(`^([0-9]+)%,([0-9]+)%$`)
	colorForm    = regexp.MustCompile(`^(#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8}|[0-9A-Fa-f]{12})|[A-Za-z]+[0-9]{0,3})$`)
	numberForm   = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
)

var (
	gravities = []string{"NorthWest", "North", "NorthEast", "West", "Center", "East", "SouthWest", "South", "SouthEast"}
	composes  = []string{
		"Over", "In", "Out", "Atop", "Xor", "Plus", "Multiply", "Screen", "Overlay", "Darken", "Lighten", "Difference", "Exclusion",
		"HardLight", "SoftLight", "ColorDodge", "ColorBurn", "Copy", "CopyAlpha",
	}
	modes     = []string{"Frame", "Unframe", "Concatenate"}
	operators = []string{"Mean", "Median", "Max", "Min", "Add"}
)

func oneOf(list ...string) func(string) bool {
	return func(v string) bool { return slices.Contains(list, v) }
}

func number(low, high float64) func(string) bool {
	return func(v string) bool {
		n, err := strconv.ParseFloat(v, 64)
		return err == nil && numberForm.MatchString(v) && n >= low && n <= high
	}
}

func integer(low, high int) func(string) bool {
	return func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && strconv.Itoa(n) == v && n >= low && n <= high
	}
}

// sides checks each number that a form found, from low to high.
func sides(form *regexp.Regexp, low, high int) func(string) bool {
	return func(v string) bool {
		parts := form.FindStringSubmatch(v)
		found := false
		for i := 1; i < len(parts); i++ {
			if parts[i] == "" {
				continue
			}
			// Offsets, after the two sides, can be 0.
			least := low
			if i > 2 && form == areaForm {
				least = 0
			}
			n, err := strconv.Atoi(parts[i])
			if err != nil || n < least || n > high {
				return false
			}
			found = true
		}
		return found
	}
}

func resizing(v string) bool {
	if strings.HasSuffix(v, "%") {
		return sides(resizeForm, 1, maxPercent)(v)
	}
	return sides(resizeForm, 1, maxSide)(v)
}

func cropping(v string) bool { return strings.ContainsAny(v, "+-") && sides(areaForm, 1, maxSide)(v) }

// spreading checks a radius and a sigma. magick picks the radius itself when it is 0.
func spreading(v string) bool {
	parts := sigmaForm.FindStringSubmatch(v)
	return parts != nil && number(0, 100)(parts[1]) && number(0.1, 100)(parts[2])
}

// modulating checks a brightness, a saturation, and a hue in percent.
func modulating(v string) bool {
	list := strings.Split(v, ",")
	return len(list) <= 3 && !slices.ContainsFunc(list, func(n string) bool { return !number(0, maxPercent)(n) })
}

// leveling checks a black point below a white point.
func leveling(v string) bool {
	parts := levelForm.FindStringSubmatch(v)
	if parts == nil || !integer(0, 100)(parts[1]) || !integer(0, 100)(parts[2]) {
		return false
	}
	black, _ := strconv.Atoi(parts[1])
	white, _ := strconv.Atoi(parts[2])
	return black < white
}

// transforms holds the operations on one image, in the order in which the flags apply.
var transforms = []option{
	{name: "background", args: []string{"-background"}, check: colorForm.MatchString, hint: "color"},
	{name: "fuzz", args: []string{"-fuzz"}, check: number(0, 100), hint: "percent", unit: "%"},
	{name: "auto-orient", args: []string{"-auto-orient"}},
	{name: "deskew", args: []string{"-deskew"}, check: number(0, 100), hint: "percent", unit: "%"},
	{name: "trim", args: []string{"-trim", "+repage"}},
	{name: "crop", args: []string{"-crop"}, check: cropping, hint: "crop"},
	{name: "resize", args: []string{"-resize"}, check: resizing, hint: "resize"},
	{name: "rotate", args: []string{"-rotate"}, check: number(-360, 360), hint: "rotate"},
	{name: "flip", args: []string{"-flip"}},
	{name: "flop", args: []string{"-flop"}},
	{name: "transparent", args: []string{"-transparent"}, check: colorForm.MatchString, hint: "color"},
	{name: "despeckle", args: []string{"-despeckle"}},
	{name: "blur", args: []string{"-blur"}, check: spreading, hint: "radius"},
	{name: "sharpen", args: []string{"-sharpen"}, check: spreading, hint: "radius"},
	{name: "normalize", args: []string{"-normalize"}},
	{name: "auto-level", args: []string{"-auto-level"}},
	{name: "equalize", args: []string{"-equalize"}},
	{name: "level", args: []string{"-level"}, check: leveling, hint: "level"},
	{name: "brightness-contrast", args: []string{"-brightness-contrast"}, check: sides(contrastForm, -100, 100), hint: "contrast"},
	{name: "gamma", args: []string{"-gamma"}, check: number(0.01, 100), hint: "gamma"},
	{name: "modulate", args: []string{"-modulate"}, check: modulating, hint: "modulate"},
	{name: "negate", args: []string{"-negate"}},
	{name: "sepia", args: []string{"-sepia-tone"}, check: number(0, 100), hint: "percent", unit: "%"},
	{name: "grayscale", args: []string{"-colorspace", "Gray"}},
	{name: "threshold", args: []string{"-threshold"}, check: number(0, 100), hint: "percent", unit: "%"},
	{name: "monochrome", args: []string{"-monochrome"}},
	{name: "posterize", args: []string{"-posterize"}, check: integer(2, 256), hint: "posterize"},
	{name: "colors", args: []string{"-colors"}, check: integer(1, 65_536), hint: "colors"},
	{name: "vignette", args: []string{"-vignette"}, check: spreading, hint: "radius"},
	{name: "border-color", args: []string{"-bordercolor"}, check: colorForm.MatchString, hint: "color"},
	{name: "border", args: []string{"-border"}, check: sides(boxForm, 0, maxSide), hint: "border"},
	{name: "gravity", args: []string{"-gravity"}, check: oneOf(gravities...), hint: "gravity"},
	{name: "extent", args: []string{"-extent"}, check: sides(boxForm, 1, maxSide), hint: "extent"},
	{name: "opaque", args: []string{"-alpha", "remove", "-alpha", "off"}},
	{name: "strip", args: []string{"-strip"}, encode: true},
	{name: "depth", args: []string{"-depth"}, check: oneOf("8", "16"), hint: "depth", encode: true},
	{name: "quality", args: []string{"-quality"}, check: integer(1, 100), hint: "quality", encode: true},
	{name: "interlace", args: []string{"-interlace"}, check: oneOf("None", "Line", "Plane"), hint: "interlace", encode: true},
}

// pairs holds the settings that only another flag uses.
var pairs = map[string][]string{
	"border-color": {"border"}, "gravity": {"extent"}, "fuzz": {"trim", "transparent"},
	"background": {"extent", "rotate", "deskew", "vignette", "opaque"},
}

// pick turns the flags of a call into arguments, first for the pixels, then for the file.
func pick(table []option, flags map[string]string) (pixels, file []string, err error) {
	for _, o := range table {
		value := flags[o.name]
		if value == "" || o.check == nil && value != "true" {
			continue
		}
		args := slices.Clone(o.args)
		if o.check != nil {
			if !o.check(value) {
				return nil, nil, invalid(o.hint, "--%s does not take this value", o.name)
			}
			// The offsets of a crop stay on the image otherwise, and move the later operations.
			if args = append(args, value+o.unit); o.name == "crop" {
				args = append(args, "+repage")
			}
		}
		if o.encode {
			file = append(file, args...)
		} else {
			pixels = append(pixels, args...)
		}
	}
	return pixels, file, nil
}

func checkPairs(flags map[string]string) error {
	for name, users := range pairs {
		used := slices.ContainsFunc(users, func(u string) bool { return flags[u] != "" && flags[u] != "false" })
		if flags[name] != "" && !used {
			return invalid("pair", "--%s needs --%s", name, strings.Join(users, " or --"))
		}
	}
	return nil
}
