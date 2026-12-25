package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// option is one setting or operation of gm. args come before the value, and check is nil for a switch.
type option struct {
	name   string
	args   []string
	check  func(string) bool
	hint   string
	encode bool
}

const (
	// maxSide keeps a typing error from filling the memory.
	maxSide    = 32_768
	maxPercent = 1_000
)

var (
	resizeForm = regexp.MustCompile(`^([0-9]+)?(?:x([0-9]+))?[!<>]?$|^([0-9]+)(?:x([0-9]+))?%$`)
	boxForm    = regexp.MustCompile(`^([0-9]+)x([0-9]+)$`)
	areaForm   = regexp.MustCompile(`^([0-9]+)x([0-9]+)(?:[+-]([0-9]+)[+-]([0-9]+))?$`)
	offsetForm = regexp.MustCompile(`^[+-]([0-9]+)[+-]([0-9]+)$`)
	sigmaForm  = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)x([0-9]+(?:\.[0-9]+)?)$`)
	colorForm  = regexp.MustCompile(`^(#([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6}|[0-9A-Fa-f]{8}|[0-9A-Fa-f]{12})|[A-Za-z]+[0-9]{0,3})$`)
	numberForm = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
)

var (
	gravities = []string{"NorthWest", "North", "NorthEast", "West", "Center", "East", "SouthWest", "South", "SouthEast"}
	composes  = []string{
		"Over", "In", "Out", "Atop", "Xor", "Plus", "Minus", "Add", "Subtract", "Difference", "Divide", "Multiply", "Bumpmap",
		"Copy", "CopyRed", "CopyGreen", "CopyBlue", "CopyOpacity",
	}
	modes = []string{"Frame", "Unframe", "Concatenate"}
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

// spreading checks a radius and a sigma. gm picks the radius itself when it is 0.
func spreading(v string) bool {
	parts := sigmaForm.FindStringSubmatch(v)
	return parts != nil && number(0, 100)(parts[1]) && number(0.1, 100)(parts[2])
}

// modulating checks a brightness, a saturation, and a hue in percent.
func modulating(v string) bool {
	list := strings.Split(v, ",")
	return len(list) <= 3 && !slices.ContainsFunc(list, func(n string) bool { return !number(0, maxPercent)(n) })
}

// transforms holds the operations on one image, in the order in which the flags apply.
var transforms = []option{
	{name: "background", args: []string{"-background"}, check: colorForm.MatchString, hint: "color"},
	{name: "auto-orient", args: []string{"-auto-orient"}},
	{name: "trim", args: []string{"-trim", "+repage"}},
	{name: "crop", args: []string{"-crop"}, check: cropping, hint: "crop"},
	{name: "resize", args: []string{"-resize"}, check: resizing, hint: "resize"},
	{name: "rotate", args: []string{"-rotate"}, check: number(-360, 360), hint: "rotate"},
	{name: "flip", args: []string{"-flip"}},
	{name: "flop", args: []string{"-flop"}},
	{name: "blur", args: []string{"-blur"}, check: spreading, hint: "radius"},
	{name: "sharpen", args: []string{"-sharpen"}, check: spreading, hint: "radius"},
	{name: "normalize", args: []string{"-normalize"}},
	{name: "negate", args: []string{"-negate"}},
	{name: "gamma", args: []string{"-gamma"}, check: number(0.01, 100), hint: "gamma"},
	{name: "modulate", args: []string{"-modulate"}, check: modulating, hint: "modulate"},
	{name: "grayscale", args: []string{"-colorspace", "GRAY"}},
	{name: "monochrome", args: []string{"-monochrome"}},
	{name: "colors", args: []string{"-colors"}, check: integer(1, 65_536), hint: "colors"},
	{name: "border-color", args: []string{"-bordercolor"}, check: colorForm.MatchString, hint: "color"},
	{name: "border", args: []string{"-border"}, check: sides(boxForm, 0, maxSide), hint: "border"},
	{name: "gravity", args: []string{"-gravity"}, check: oneOf(gravities...), hint: "gravity"},
	{name: "extent", args: []string{"-extent"}, check: sides(boxForm, 1, maxSide), hint: "extent"},
	{name: "strip", args: []string{"-strip"}},
	{name: "depth", args: []string{"-depth"}, check: oneOf("8", "16"), hint: "depth", encode: true},
	{name: "quality", args: []string{"-quality"}, check: integer(1, 100), hint: "quality", encode: true},
	{name: "interlace", args: []string{"-interlace"}, check: oneOf("None", "Line", "Plane"), hint: "interlace", encode: true},
}

// pairs holds the settings that only another flag uses.
var pairs = map[string][]string{
	"border-color": {"border"}, "gravity": {"extent"}, "background": {"extent", "rotate"},
}

// pick turns the flags of a call into arguments, first for the pixels, then for the file.
func pick(table []option, flags map[string]string) (pixels, file []string, err error) {
	for _, o := range table {
		value := flags[o.name]
		if value == "" || o.check == nil && value != "true" {
			continue
		}
		args := append([]string{}, o.args...)
		if o.check != nil {
			if !o.check(value) {
				return nil, nil, invalid(o.hint, "--%s does not take this value", o.name)
			}
			// The offsets of a crop stay on the image otherwise, and move it in a GIF or a PNG file.
			if args = append(args, value); o.name == "crop" {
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
		if flags[name] != "" && !slices.ContainsFunc(users, func(u string) bool { return flags[u] != "" }) {
			return invalid("pair", "--%s needs --%s", name, strings.Join(users, " or --"))
		}
	}
	return nil
}
