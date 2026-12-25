package client

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	// maxData is above the largest input of 16 structured symbols: 16 times 7089 digits.
	maxData = 113_440
	// maxEdge bounds the memory that the check of a decoded image takes.
	maxEdge = 8192
	// maxShowMargin keeps the largest drawing under the output limit of sdk/wrap, as sources/qrencode-limits.txt shows.
	maxShowMargin = 100
)

// types maps each format and style of the provider to the -t value of qrencode.
var (
	formats = map[string]string{"png": "PNG", "png32": "PNG32", "svg": "SVG", "eps": "EPS", "xpm": "XPM"}
	styles  = map[string]string{
		"ascii": "ASCII", "ascii-inverted": "ASCIIi", "utf8": "UTF8", "utf8-inverted": "UTF8i", "ansi": "ANSI", "ansi256": "ANSI256",
		"ansiutf8": "ANSIUTF8", "ansiutf8-inverted": "ANSIUTF8i", "ansi256utf8": "ANSI256UTF8",
	}
)

// Options holds the flags as the caller wrote them. An empty value keeps the default.
type Options struct {
	Text, Input                                 string
	Level, Version, Margin                      string
	Format, Size, DPI, Foreground, Background   string
	Micro, StrictVersion, IgnoreCase, EightBits bool
}

// symbol holds the checked options.
type symbol struct {
	Options
	version, margin, size, dpi int
	fore, back                 color.NRGBA
	dataBytes                  int
}

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

func number(name, value string, low, high, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, invalid("range", "--%s must be from %d to %d", name, low, high)
	}
	return n, nil
}

func parseColor(name, value string, fallback color.NRGBA) (color.NRGBA, error) {
	if value == "" {
		return fallback, nil
	}
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 3 && len(raw) != 4 {
		return color.NRGBA{}, invalid("color", "--%s must be RRGGBB or RRGGBBAA", name)
	}
	raw = append(raw, 0xff)
	return color.NRGBA{R: raw[0], G: raw[1], B: raw[2], A: raw[3]}, nil
}

// prepare checks every option that both an image and a drawing use, and reads the data.
func (o Options) prepare() (symbol, error) {
	s := symbol{Options: o}
	levels, versions, margin := "LMQH", 40, 4
	if o.Micro {
		levels, versions, margin = "LMQ", 4, 2
	}
	if s.Level == "" {
		s.Level = "L"
	}
	if len(s.Level) != 1 || !strings.Contains(levels, s.Level) {
		return s, invalid("level", "--level must be one letter of %s", levels)
	}
	var err error
	if s.version, err = number("symbol-version", o.Version, 1, versions, 0); err != nil {
		return s, err
	}
	if o.StrictVersion && s.version == 0 {
		return s, invalid("strict", "--strict-version needs --symbol-version")
	}
	if s.margin, err = number("margin", o.Margin, 0, 1000, margin); err != nil {
		return s, err
	}
	s.dataBytes, err = o.checkData()
	return s, err
}

// checkData refuses the data that qrencode would cut short with exit 0.
func (o Options) checkData() (int, error) {
	if (o.Text == "") == (o.Input == "") {
		return 0, invalid("data", "give nonempty data in either --text or --input")
	}
	if o.IgnoreCase && o.EightBits {
		return 0, invalid("data", "--ignore-case and --eight-bit exclude each other")
	}
	data := []byte(o.Text)
	if o.Input != "" {
		if err := platform.CheckRegularInput(o.Input); err != nil {
			return 0, invalid("input", "%s", err)
		}
		f, err := os.Open(o.Input)
		if err != nil {
			return 0, invalid("input", "%s", err)
		}
		defer func() { _ = f.Close() }()
		if data, err = io.ReadAll(io.LimitReader(f, maxData+1)); err != nil {
			return 0, err
		}
	}
	switch {
	case len(data) == 0:
		return 0, invalid("data", "the input file is empty")
	case len(data) > maxData:
		return 0, &TooLargeError{}
	case !o.EightBits && bytes.IndexByte(data, 0) >= 0:
		return 0, invalid("binary", "the data holds a NUL byte")
	}
	return len(data), nil
}

// prepareImage adds the options of an image file.
func (o Options) prepareImage(output string) (symbol, error) {
	if output == "" {
		return symbol{}, invalid("output", "the output path is empty")
	}
	if o.Format == "" {
		o.Format = strings.ToLower(strings.TrimPrefix(filepath.Ext(output), "."))
	}
	if formats[o.Format] == "" {
		return symbol{}, invalid("format", "no image format for this output")
	}
	s, err := o.prepare()
	if err != nil {
		return s, err
	}
	if s.size, err = number("size", o.Size, 1, 1000, 3); err != nil {
		return s, err
	}
	if s.dpi, err = number("dpi", o.DPI, 1, 100_000, 72); err != nil {
		return s, err
	}
	if s.fore, err = parseColor("foreground", o.Foreground, color.NRGBA{A: 0xff}); err != nil {
		return s, err
	}
	if s.back, err = parseColor("background", o.Background, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}); err != nil {
		return s, err
	}
	colored := o.Foreground != "" || o.Background != ""
	switch {
	case s.fore == s.back:
		return s, invalid("color", "the foreground and the background are the same color")
	case o.Format == "xpm" && colored:
		return s, invalid("color", "an XPM image takes no color")
	case o.Format == "eps" && (s.fore.A != 0xff || s.back.A != 0xff):
		return s, invalid("color", "an EPS image has no transparency")
	case o.DPI != "" && slices.Contains([]string{"eps", "xpm"}, o.Format):
		return s, invalid("dpi", "only PNG and SVG images hold a DPI")
	}
	return s, nil
}

// args gives the arguments of one call, with the data last.
func (s symbol) args(kind string, margin int, output string, more ...string) []string {
	args := append([]string{"-t", kind, "-m", strconv.Itoa(margin), "-l", s.Level, "-o", output}, more...)
	if s.version != 0 {
		args = append(args, "-v", strconv.Itoa(s.version))
	}
	for _, f := range []struct {
		on   bool
		flag string
	}{{s.Micro, "-M"}, {s.StrictVersion, "--strict-version"}, {s.IgnoreCase, "-i"}, {s.EightBits, "-8"}} {
		if f.on {
			args = append(args, f.flag)
		}
	}
	if s.Input != "" {
		return append(args, "-r", platform.FileArg(s.Input))
	}
	return append(args, "--", s.Text)
}

func (s symbol) imageArgs(output string, more ...string) []string {
	more = append(more, "-s", strconv.Itoa(s.size), "-d", strconv.Itoa(s.dpi))
	if s.Foreground != "" {
		more = append(more, "--foreground="+s.Foreground)
	}
	if s.Background != "" {
		more = append(more, "--background="+s.Background)
	}
	return s.args(formats[s.Format], s.margin, output, more...)
}
