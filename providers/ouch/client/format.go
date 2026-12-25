package client

import (
	"slices"
	"strings"
)

// format is one archive format, or none, inside zero or more streams in the order of their use.
type format struct {
	archive string
	streams []string
}

// extensions gives the formats behind each extension that ouch 0.8.3 accepts.
var extensions = map[string][]string{
	"tar": {"tar"}, "cbt": {"tar"}, "zip": {"zip"}, "cbz": {"zip"}, "epub": {"zip"},
	"7z": {"7z"}, "cb7": {"7z"}, "rar": {"rar"}, "cbr": {"rar"},
	"gz": {"gz"}, "bz": {"bz2"}, "bz2": {"bz2"}, "bz3": {"bz3"}, "lz4": {"lz4"}, "xz": {"xz"},
	"lzma": {"lzma"}, "lz": {"lz"}, "sz": {"sz"}, "zst": {"zst"}, "br": {"br"},
	"tgz": {"tar", "gz"}, "tbz": {"tar", "bz2"}, "tbz2": {"tar", "bz2"}, "tbz3": {"tar", "bz3"},
	"tlz4": {"tar", "lz4"}, "txz": {"tar", "xz"}, "tlzma": {"tar", "lzma"}, "tsz": {"tar", "sz"},
	"tzst": {"tar", "zst"}, "tlz": {"tar", "lz"},
}

var archives = []string{"tar", "zip", "7z", "rar"}

// levels gives the values that change the result of a format. A level changes nothing in any other format.
var levels = map[string][2]int{
	"gz": {0, 9}, "xz": {0, 9}, "lz": {0, 9}, "lzma": {0, 9}, "bz2": {1, 9}, "br": {0, 11}, "zst": {0, 22},
}

func (f format) empty() bool { return f.archive == "" && len(f.streams) == 0 }

func (f format) String() string {
	if f.archive == "" {
		return strings.Join(f.streams, ".")
	}
	return strings.Join(append([]string{f.archive}, f.streams...), ".")
}

// outer puts the formats of one extension inside the streams that the name showed so far.
func (f *format) outer(parts []string) {
	if slices.Contains(archives, parts[0]) {
		f.archive, parts = parts[0], parts[1:]
	}
	f.streams = append(slices.Clone(parts), f.streams...)
}

// splitName reads the extensions of a file name from its end, up to an archive format or an unknown word.
func splitName(name string) (stem string, f format) {
	for f.archive == "" {
		at := strings.LastIndexByte(name, '.')
		parts, known := extensions[name[at+1:]]
		if at < 0 || !known {
			break
		}
		name = name[:at]
		f.outer(parts)
	}
	return name, f
}

// parseFormat reads --format, where each word is a format and an archive format comes first.
func parseFormat(text string) (format, error) {
	rest, f := splitName("." + strings.TrimPrefix(text, "."))
	if rest != "" || f.empty() {
		return f, invalid("format", "invalid --format value")
	}
	return f, nil
}

// levelArgs checks that the level changes the result, and gives the option of ouch.
func (f format) levelArgs(level *int, fast, slow bool) ([]string, error) {
	if level == nil && !fast && !slow {
		return nil, nil
	}
	leveled := 0
	for _, s := range f.streams {
		bounds, ok := levels[s]
		if !ok {
			continue
		}
		leveled++
		if level != nil && (*level < bounds[0] || *level > bounds[1]) {
			return nil, invalid("level", "%s takes a level from %d to %d", s, bounds[0], bounds[1])
		}
	}
	switch {
	case leveled == 0:
		return nil, invalid("level", "a level changes nothing in the format %s", f)
	case fast:
		return []string{"--fast"}, nil
	case slow:
		return []string{"--slow"}, nil
	}
	return []string{"--level", itoa(*level)}, nil
}
