package client

import "strings"

func parseFormats(text string, devices bool) ([]FormatEntry, error) {
	lines := strings.Split(text, "\n")
	header := "Formats:"
	flagWidth := 3
	if devices {
		header = "Devices:"
		flagWidth = 2
	}
	idx := findHeader(lines, header)
	if idx < 0 {
		return nil, malformed("formats table")
	}
	sep := findDashSeparator(lines, idx+1)
	if sep < 0 {
		return nil, malformed("formats table")
	}
	var out []FormatEntry
	for _, line := range lines[sep+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 1+flagWidth+1 {
			return nil, malformed("formats row")
		}
		flags := line[1 : 1+flagWidth]
		rest := strings.TrimSpace(line[1+flagWidth:])
		name, desc := splitWordRest(rest)
		if name == "" {
			return nil, malformed("formats row")
		}
		out = append(out, FormatEntry{
			Name:        name,
			Description: desc,
			Demux:       flags[0] == 'D',
			Mux:         flags[1] == 'E',
			Device:      devices || (flagWidth == 3 && flags[2] == 'd'),
		})
	}
	if len(out) == 0 {
		return nil, malformed("formats table")
	}
	return out, nil
}

func parseCodecs(text string) ([]CodecEntry, error) {
	lines := strings.Split(text, "\n")
	idx := findHeader(lines, "Codecs:")
	if idx < 0 {
		return nil, malformed("codecs table")
	}
	sep := findDashSeparator(lines, idx+1)
	if sep < 0 {
		return nil, malformed("codecs table")
	}
	var out []CodecEntry
	for _, line := range lines[sep+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 8 {
			return nil, malformed("codecs row")
		}
		flags := line[1:7]
		rest := strings.TrimSpace(line[7:])
		name, desc := splitWordRest(rest)
		if name == "" {
			return nil, malformed("codecs row")
		}
		out = append(out, CodecEntry{
			Name:        name,
			Description: desc,
			MediaType:   mediaTypeChar(flags[2]),
			Decode:      flags[0] == 'D',
			Encode:      flags[1] == 'E',
			IntraOnly:   flags[3] == 'I',
			Lossy:       flags[4] == 'L',
			Lossless:    flags[5] == 'S',
		})
	}
	if len(out) == 0 {
		return nil, malformed("codecs table")
	}
	return out, nil
}

func parseEncodersDecoders(text string, encoder bool) ([]CodecEntry, error) {
	lines := strings.Split(text, "\n")
	header := "Decoders:"
	if encoder {
		header = "Encoders:"
	}
	idx := findHeader(lines, header)
	if idx < 0 {
		return nil, malformed("codec list")
	}
	sep := findDashSeparator(lines, idx+1)
	if sep < 0 {
		return nil, malformed("codec list")
	}
	var out []CodecEntry
	for _, line := range lines[sep+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 8 {
			return nil, malformed("codec list row")
		}
		flags := line[1:7]
		rest := strings.TrimSpace(line[7:])
		name, desc := splitWordRest(rest)
		if name == "" {
			return nil, malformed("codec list row")
		}
		out = append(out, CodecEntry{
			Name:         name,
			Description:  desc,
			MediaType:    mediaTypeChar(flags[0]),
			Encode:       encoder,
			Decode:       !encoder,
			FrameThreads: flags[1] == 'F',
			SliceThreads: flags[2] == 'S',
			Experimental: flags[3] == 'X',
		})
	}
	if len(out) == 0 {
		return nil, malformed("codec list")
	}
	return out, nil
}

func parseFilters(text string) ([]FilterEntry, error) {
	lines := strings.Split(text, "\n")
	idx := findHeader(lines, "Filters:")
	if idx < 0 {
		return nil, malformed("filters table")
	}
	sep := findDashSeparator(lines, idx+1)
	if sep < 0 {
		return nil, malformed("filters table")
	}
	var out []FilterEntry
	for _, line := range lines[sep+1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		flags, rest := splitWordRest(trimmed)
		name, rest := splitWordRest(rest)
		ioSpec, desc := splitWordRest(rest)
		if len(flags) < 2 || name == "" || ioSpec == "" {
			return nil, malformed("filters row")
		}
		out = append(out, FilterEntry{
			Name:         name,
			IO:           ioSpec,
			Description:  desc,
			Timeline:     flags[0] == 'T',
			SliceThreads: flags[1] == 'S',
		})
	}
	if len(out) == 0 {
		return nil, malformed("filters table")
	}
	return out, nil
}

func findHeader(lines []string, want string) int {
	for i, line := range lines {
		if strings.TrimSpace(line) == want {
			return i
		}
	}
	return -1
}

func findDashSeparator(lines []string, start int) int {
	for i := start; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if len(trimmed) >= 3 && strings.Trim(trimmed, "-") == "" {
			return i
		}
	}
	return -1
}

func splitWordRest(s string) (string, string) {
	for i := range len(s) {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i], strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

func mediaTypeChar(c byte) string {
	switch c {
	case 'V':
		return "video"
	case 'A':
		return "audio"
	case 'S':
		return "subtitle"
	case 'D':
		return "data"
	case 'T':
		return "attachment"
	default:
		return "unknown"
	}
}
