package client

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// format is one file type of sox. Its name is also its file extension.
type format struct {
	name string
	// write tells whether sox writes the type, and the client can check it.
	write bool
	// bare means that the file holds samples alone, so the caller gives their rate.
	bare bool
	// counted means that the header holds the number of samples, and that sox keeps it for a cut file.
	counted bool
}

// A voc file is for reading only, because sox drops the last samples of those that it writes.
// sd2 is left out, because it keeps its rate in a second file that sox names itself.
// The types come from sources/sox-help-format.txt, and the runs of sources/sox-cut-runs.txt sort them.
// Types that sox reads through ffmpeg are left out, because ffmpeg can open other files and addresses.
const (
	countedTypes  = "wav amb wavpcm flac aif aiff aifc aiffc au snd avr 8svx svx dff dsf htk sndt sox sph nist wv wve prc amr-nb anb"
	looseTypes    = "caf fap ircam sf mat mat4 mat5 maud mpc mpc2k paf pvf sndr smp txw hcom dat w64 mp2 mp3 ogg vorbis gsm lpc lpc10 sln cvs cvsd dvms vms cdda cda cdr pcm gsrt"
	readOnlyTypes = "opus voc mp1 m1a amr-wb awb xa nsp wsd mod xi sds"
	bareTypes     = "raw s8 s16 s24 s32 u8 u16 u24 u32 f32 f64 al la ul lu ima vox cvu"
)

func pickFormat(path, name string) (format, bool) {
	if name == "" {
		name = strings.TrimPrefix(filepath.Ext(path), ".")
	}
	name = strings.ToLower(name)
	in := func(list string) bool { return name != "" && slices.Contains(strings.Fields(list), name) }
	f := format{name: name, bare: in(bareTypes), counted: in(countedTypes)}
	f.write = f.bare || f.counted || in(looseTypes)
	return f, f.write || in(readOnlyTypes)
}

// width gives the bits per sample of a bare type, or 0 for a type with a header.
func (f format) width(l layout) int {
	switch {
	case !f.bare:
		return 0
	case f.name == "raw":
		return l.bits
	case f.name == "ima" || f.name == "vox":
		return 4
	case f.name == "cvu":
		return 1
	case len(f.name) == len("al") && f.name != "s8" && f.name != "u8":
		return 8
	}
	bits, _ := strconv.Atoi(f.name[1:])
	return bits
}

// ordered names the types with a header whose byte order sox can choose.
const ordered = "wav wavpcm aif aiff aifc aiffc au snd sph nist"

// checkOrder refuses an order that sox would ignore without a word, as sources/sox-order-runs.txt shows.
func (f format) checkOrder(l layout, writing bool) error {
	width := f.width(l)
	adpcm, reversed := f.name == "ima" || f.name == "vox", f.name == "la" || f.name == "lu"
	if (l.flipBits || l.flipHalfs) && (width == 0 || width > 8 || writing && adpcm) || l.flipBits && reversed {
		return invalid("order", "sox keeps the order of the bits in this type")
	}
	if l.endian != "" && width <= 8 && !slices.Contains(strings.Fields(ordered), f.name) {
		return invalid("order", "sox keeps the order of the bytes in this type")
	}
	return nil
}

// fixed gives the only rate and number of channels of a type whose file cannot name them.
// sox writes other ones without a word, and the file then plays too long or too short.
func (f format) fixed() layout {
	switch f.name {
	case "gsm":
		return layout{channels: 1}
	case "cvs", "cvsd":
		return layout{channels: 1, rate: 8000}
	case "pcm":
		return layout{channels: 2}
	}
	return layout{}
}

// tags tells whether sox writes the comments of the type as ID3 text, which holds Latin-1 letters only.
func (f format) tags() bool { return f.name == "mp3" }

var encodings = []string{"signed-integer", "unsigned-integer", "floating-point", "a-law", "mu-law", "ima-adpcm", "ms-adpcm", "oki-adpcm", "gsm-full-rate"}

// layout says how the samples of a file are stored. A zero field leaves the choice to sox.
type layout struct {
	rate                float64
	channels, bits      int
	encoding, endian    string
	flipBits, flipHalfs bool
}

// parseLayout reads the flags that start with the prefix, such as input-rate.
func parseLayout(flags map[string]string, prefix string) (layout, error) {
	get := func(name string) string { return flags[prefix+name] }
	l := layout{encoding: get("encoding"), endian: get("endian"), flipBits: get("reverse-bits") == "true", flipHalfs: get("reverse-nibbles") == "true"}
	var err error
	if text := get("rate"); text != "" {
		if l.rate, err = strconv.ParseFloat(text, 64); err != nil || !(l.rate >= 1 && l.rate <= 100_000_000) {
			return l, invalid("rate", "--%srate is out of range", prefix)
		}
	}
	if text := get("channels"); text != "" {
		if l.channels, err = strconv.Atoi(text); err != nil || l.channels < 1 || l.channels > 256 {
			return l, invalid("channels", "--%schannels is out of range", prefix)
		}
	}
	if text := get("bits"); text != "" {
		if l.bits, err = strconv.Atoi(text); err != nil || l.bits < 1 || l.bits > 64 {
			return l, invalid("encoding", "--%sbits is out of range", prefix)
		}
	}
	if l.encoding != "" && !slices.Contains(encodings, l.encoding) {
		return l, invalid("encoding", "--%sencoding is unknown", prefix)
	}
	if l.endian != "" && l.endian != "little" && l.endian != "big" {
		return l, invalid("encoding", "--%sendian is unknown", prefix)
	}
	return l, nil
}

func (l layout) args() []string {
	var args []string
	if l.rate > 0 {
		args = append(args, "-r", strconv.FormatFloat(l.rate, 'f', -1, 64))
	}
	if l.channels > 0 {
		args = append(args, "-c", strconv.Itoa(l.channels))
	}
	if l.bits > 0 {
		args = append(args, "-b", strconv.Itoa(l.bits))
	}
	if l.encoding != "" {
		args = append(args, "-e", l.encoding)
	}
	if l.endian != "" {
		args = append(args, "--endian", l.endian)
	}
	if l.flipBits {
		args = append(args, "-X")
	}
	if l.flipHalfs {
		args = append(args, "-N")
	}
	return args
}
