package client

import (
	"context"
	"strings"
)

type ListItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
}

type ListResult struct {
	Kind  string     `json:"kind"`
	Count int        `json:"count"`
	Items []ListItem `json:"items"`
}

type listSpec struct {
	flag   string
	header string
	prefix string
	format listFormat
}

type listFormat uint8

const (
	fmtNamedDesc listFormat = iota
	fmtFilters
	fmtPlainLines
	fmtCommands
	fmtKeys
)

var listSpecs = map[string]listSpec{
	"video-outputs": {flag: "--vo=help", header: "Available video outputs:", format: fmtNamedDesc},
	"audio-outputs": {flag: "--ao=help", header: "Available audio outputs:", format: fmtNamedDesc},
	"video-codecs":  {flag: "--ovc=help", header: "Available output video codecs:", prefix: "--ovc=", format: fmtNamedDesc},
	"audio-codecs":  {flag: "--oac=help", header: "Available output audio codecs:", prefix: "--oac=", format: fmtNamedDesc},
	"formats":       {flag: "--of=help", header: "Available output formats:", prefix: "--of=", format: fmtNamedDesc},
	"video-filters": {flag: "--vf=help", header: "Available video filters:", format: fmtFilters},
	"audio-filters": {flag: "--af=help", header: "Available audio filters:", format: fmtFilters},
	"profiles":      {flag: "--profile=help", header: "Available profiles:", format: fmtPlainLines},
	"protocols":     {flag: "--list-protocols", header: "Protocols:", format: fmtPlainLines},
	"properties":    {flag: "--list-properties", header: "Name", format: fmtPlainLines},
	"scalers":       {flag: "--scale=help", header: "Valid values for option scale are:", format: fmtPlainLines},
	"commands":      {flag: "--input-cmdlist", format: fmtCommands},
	"keys":          {flag: "--input-keylist", format: fmtKeys},
}

var ValidListKinds = []string{
	"video-outputs", "audio-outputs", "video-codecs", "audio-codecs",
	"formats", "video-filters", "audio-filters", "profiles",
	"protocols", "properties", "scalers", "commands", "keys",
}

func (c *Client) List(ctx context.Context, kind string) (ListResult, error) {
	spec, ok := listSpecs[kind]
	if !ok {
		return ListResult{}, validateChoice("kind", kind, ValidListKinds)
	}
	raw, err := c.invoke(ctx, "", modeList, largeOutput, listTimeout, "--no-config", spec.flag)
	if err != nil {
		return ListResult{}, err
	}
	items, err := parseListOutput(kind, spec, raw.stdout)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{Kind: kind, Count: len(items), Items: items}, nil
}

func parseListOutput(kind string, spec listSpec, stdout []byte) ([]ListItem, error) {
	lines := strings.Split(string(stdout), "\n")
	switch spec.format {
	case fmtNamedDesc:
		return parseNamedDesc(kind, spec.header, spec.prefix, lines)
	case fmtFilters:
		return parseFilters(kind, spec.header, lines)
	case fmtPlainLines:
		return parsePlainLines(kind, spec.header, lines)
	case fmtCommands:
		return parseCommands(lines)
	case fmtKeys:
		return parseKeys(lines)
	default:
		return nil, &RuntimeError{Reason: "unknown mpv list format"}
	}
}

func parseNamedDesc(kind, header, prefix string, lines []string) ([]ListItem, error) {
	var items []ListItem
	seenHeader := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if !seenHeader {
			if trimmed == header {
				seenHeader = true
				continue
			}
			return nil, &RuntimeError{Reason: "mpv returned unexpected header for " + kind}
		}
		name, desc := splitTwoColumns(trimmed)
		if prefix != "" {
			stripped, ok := strings.CutPrefix(name, prefix)
			if !ok || stripped == "" {
				return nil, &RuntimeError{Reason: "mpv returned unexpected entry for " + kind}
			}
			name = stripped
		}
		if name == "" {
			return nil, &RuntimeError{Reason: "mpv returned empty entry for " + kind}
		}
		items = append(items, ListItem{Name: name, Description: desc})
	}
	if !seenHeader || len(items) == 0 {
		return nil, &RuntimeError{Reason: "mpv returned empty list for " + kind}
	}
	return items, nil
}

func parseFilters(kind, header string, lines []string) ([]ListItem, error) {
	var items []ListItem
	category := ""
	seenHeader := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if trimmed == header {
			seenHeader = true
			category = "builtin"
			continue
		}
		if trimmed == "Available libavfilter filters:" {
			category = "libavfilter"
			continue
		}
		if _, isNote := strings.CutPrefix(trimmed, "If libavfilter filters clash"); isNote {
			break
		}
		if _, isNote := strings.CutPrefix(trimmed, "Get help on individual entries"); isNote {
			break
		}
		if !seenHeader {
			return nil, &RuntimeError{Reason: "mpv returned unexpected header for " + kind}
		}
		name, desc := splitTwoColumns(trimmed)
		if name == "" {
			continue
		}
		items = append(items, ListItem{Name: name, Description: desc, Category: category})
	}
	if !seenHeader || len(items) == 0 {
		return nil, &RuntimeError{Reason: "mpv returned empty filter list for " + kind}
	}
	return items, nil
}

func parsePlainLines(kind, header string, lines []string) ([]ListItem, error) {
	var items []ListItem
	seenHeader := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if !seenHeader {
			if trimmed == header {
				seenHeader = true
				continue
			}
			return nil, &RuntimeError{Reason: "mpv returned unexpected header for " + kind}
		}
		if _, isTotal := strings.CutPrefix(trimmed, "Total:"); isTotal {
			break
		}
		items = append(items, ListItem{Name: trimmed})
	}
	if !seenHeader || len(items) == 0 {
		return nil, &RuntimeError{Reason: "mpv returned empty list for " + kind}
	}
	return items, nil
}

func parseCommands(lines []string) ([]ListItem, error) {
	var items []ListItem
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		name, desc := splitTwoColumns(trimmed)
		if name == "" {
			return nil, &RuntimeError{Reason: "mpv returned malformed command entry"}
		}
		items = append(items, ListItem{Name: name, Description: desc})
	}
	if len(items) == 0 {
		return nil, &RuntimeError{Reason: "mpv returned empty command list"}
	}
	return items, nil
}

func parseKeys(lines []string) ([]ListItem, error) {
	var items []ListItem
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.IndexByte(trimmed, ' ') >= 0 {
			return nil, &RuntimeError{Reason: "mpv returned malformed key entry"}
		}
		items = append(items, ListItem{Name: trimmed})
	}
	if len(items) == 0 {
		return nil, &RuntimeError{Reason: "mpv returned empty key list"}
	}
	return items, nil
}

func splitTwoColumns(s string) (string, string) {
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx:])
}
