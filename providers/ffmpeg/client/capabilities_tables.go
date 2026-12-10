package client

import (
	"strconv"
	"strings"
)

func parsePixelFormats(text string) ([]PixelFormatEntry, error) {
	lines := strings.Split(text, "\n")
	idx := findHeader(lines, "Pixel formats:")
	if idx < 0 {
		return nil, malformed("pixel formats table")
	}
	sep := findDashSeparator(lines, idx+1)
	if sep < 0 {
		return nil, malformed("pixel formats table")
	}
	var out []PixelFormatEntry
	for _, line := range lines[sep+1:] {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 5 || len(fields[0]) != 5 {
			return nil, malformed("pixel formats row")
		}
		comps, err1 := strconv.Atoi(fields[2])
		bpp, err2 := strconv.Atoi(fields[3])
		if err1 != nil || err2 != nil {
			return nil, malformed("pixel formats row")
		}
		f := fields[0]
		out = append(out, PixelFormatEntry{
			Name:         fields[1],
			Input:        f[0] == 'I',
			Output:       f[1] == 'O',
			Hardware:     f[2] == 'H',
			Paletted:     f[3] == 'P',
			Bitstream:    f[4] == 'B',
			Components:   comps,
			BitsPerPixel: bpp,
			BitDepths:    fields[4],
		})
	}
	if len(out) == 0 {
		return nil, malformed("pixel formats table")
	}
	return out, nil
}

func parseSampleFormats(text string) ([]SampleFormatEntry, error) {
	lines := strings.Split(text, "\n")
	idx := -1
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "name" && fields[1] == "depth" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, malformed("sample formats table")
	}
	var out []SampleFormatEntry
	for _, line := range lines[idx+1:] {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, malformed("sample formats row")
		}
		depth, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, malformed("sample formats row")
		}
		out = append(out, SampleFormatEntry{Name: fields[0], Depth: depth})
	}
	if len(out) == 0 {
		return nil, malformed("sample formats table")
	}
	return out, nil
}

func parseChannelLayouts(text string) (ChannelLayoutsResult, error) {
	lines := strings.Split(text, "\n")
	chIdx := findHeader(lines, "Individual channels:")
	lyIdx := findHeader(lines, "Standard channel layouts:")
	if chIdx < 0 || lyIdx < 0 || lyIdx <= chIdx {
		return ChannelLayoutsResult{}, malformed("channel layouts table")
	}
	var res ChannelLayoutsResult
	for _, line := range lines[chIdx+2 : lyIdx] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		name, desc := splitWordRest(trimmed)
		if name == "" {
			return ChannelLayoutsResult{}, malformed("channel row")
		}
		res.Channels = append(res.Channels, ChannelEntry{Name: name, Description: desc})
	}
	for _, line := range lines[lyIdx+2:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		name, decomp := splitWordRest(trimmed)
		if name == "" {
			return ChannelLayoutsResult{}, malformed("layout row")
		}
		res.Layouts = append(res.Layouts, ChannelLayoutEntry{Name: name, Decomposition: decomp})
	}
	if len(res.Channels) == 0 || len(res.Layouts) == 0 {
		return ChannelLayoutsResult{}, malformed("channel layouts table")
	}
	return res, nil
}

func parseSimpleList(text, header, label string) ([]string, error) {
	lines := strings.Split(text, "\n")
	idx := findHeader(lines, header)
	if idx < 0 {
		return nil, malformed(label)
	}
	var out []string
	for _, line := range lines[idx+1:] {
		if name := strings.TrimSpace(line); name != "" {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, malformed(label)
	}
	return out, nil
}

func parseProtocols(text string) (ProtocolsResult, error) {
	lines := strings.Split(text, "\n")
	if findHeader(lines, "Supported file protocols:") < 0 {
		return ProtocolsResult{}, malformed("protocols list")
	}
	var res ProtocolsResult
	section := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "", "Supported file protocols:":
			continue
		case "Input:":
			section = "in"
		case "Output:":
			section = "out"
		default:
			switch section {
			case "in":
				res.Input = append(res.Input, trimmed)
			case "out":
				res.Output = append(res.Output, trimmed)
			default:
				return ProtocolsResult{}, malformed("protocols list")
			}
		}
	}
	if len(res.Input) == 0 || len(res.Output) == 0 {
		return ProtocolsResult{}, malformed("protocols list")
	}
	return res, nil
}

func parseDispositions(text string) ([]string, error) {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if len(strings.Fields(trimmed)) != 1 {
			return nil, malformed("dispositions list")
		}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil, malformed("dispositions list")
	}
	return out, nil
}

func parseColors(text string) ([]ColorEntry, error) {
	lines := strings.Split(text, "\n")
	idx := -1
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "name" && fields[1] == "#RRGGBB" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, malformed("colors table")
	}
	var out []ColorEntry
	for _, line := range lines[idx+1:] {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, malformed("colors row")
		}
		if _, ok := strings.CutPrefix(fields[1], "#"); !ok {
			return nil, malformed("colors row")
		}
		out = append(out, ColorEntry{Name: fields[0], Hex: fields[1]})
	}
	if len(out) == 0 {
		return nil, malformed("colors table")
	}
	return out, nil
}

func parseDeviceEndpoints(text, prefix string) ([]DeviceEndpoint, error) {
	lines := strings.Split(text, "\n")
	idx := -1
	for i, line := range lines {
		if _, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, malformed("device endpoint list")
	}
	out := []DeviceEndpoint{}
	for _, line := range lines[idx+1:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		isDefault := false
		var rest string
		if r, ok := strings.CutPrefix(line, "* "); ok {
			isDefault = true
			rest = r
		} else if r, ok := strings.CutPrefix(line, "  "); ok {
			rest = r
		} else {
			return nil, malformed("device endpoint row")
		}
		name, tail := splitWordRest(strings.TrimSpace(rest))
		if name == "" {
			return nil, malformed("device endpoint row")
		}
		desc := tail
		if _, afterOpen, ok := strings.Cut(tail, "["); ok {
			if beforeClose, _, closed := strings.Cut(afterOpen, "]"); closed {
				desc = beforeClose
			}
		}
		out = append(out, DeviceEndpoint{Name: name, Description: desc, Default: isDefault})
	}
	return out, nil
}
