package client

import (
	"strconv"
	"strings"
)

func parseInspectStderr(input, stderr string) (InspectResult, error) {
	res := InspectResult{Input: input, Streams: []StreamInfo{}}
	lines := strings.Split(stderr, "\n")
	inInput := false
	inMeta := false
	curStream := -1
	for _, rawLine := range lines {
		if rest, ok := strings.CutPrefix(rawLine, "Input #0, "); ok {
			format, _, cutOK := strings.Cut(rest, ", from ")
			if !cutOK || strings.TrimSpace(format) == "" {
				return InspectResult{}, malformed("input header")
			}
			res.Format = strings.TrimSpace(format)
			inInput = true
			inMeta = false
			curStream = -1
			continue
		}
		if !inInput {
			continue
		}
		if rawLine != "" && rawLine[0] != ' ' {
			break
		}
		trimmed := strings.TrimSpace(rawLine)
		if rest, ok := strings.CutPrefix(trimmed, "Duration: "); ok {
			inMeta = false
			parseDurationLine(rest, &res)
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "Stream #"); ok {
			inMeta = false
			st, ok := parseStreamLine(rest)
			if !ok {
				return InspectResult{}, malformed("stream line")
			}
			res.Streams = append(res.Streams, st)
			curStream = len(res.Streams) - 1
			continue
		}
		if trimmed == "Metadata:" {
			inMeta = true
			continue
		}
		if inMeta {
			if key, val, ok := strings.Cut(trimmed, ":"); ok {
				key = strings.TrimSpace(key)
				val = strings.TrimSpace(val)
				if key == "" {
					continue
				}
				if curStream >= 0 {
					if res.Streams[curStream].Metadata == nil {
						res.Streams[curStream].Metadata = map[string]string{}
					}
					res.Streams[curStream].Metadata[key] = val
				} else {
					if res.Metadata == nil {
						res.Metadata = map[string]string{}
					}
					res.Metadata[key] = val
				}
			}
		}
	}
	if res.Format == "" {
		return InspectResult{}, malformed("inspect output")
	}
	return res, nil
}

func parseDurationLine(rest string, res *InspectResult) {
	parts := strings.Split(rest, ",")
	if len(parts) > 0 {
		res.Duration = strings.TrimSpace(parts[0])
	}
	for _, part := range parts[1:] {
		p := strings.TrimSpace(part)
		if v, ok := strings.CutPrefix(p, "start: "); ok {
			res.Start = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(p, "bitrate: "); ok {
			res.Bitrate = strings.TrimSpace(v)
		}
	}
}

func parseStreamLine(rest string) (StreamInfo, bool) {
	head, body, ok := strings.Cut(rest, ": ")
	if !ok {
		return StreamInfo{}, false
	}
	kind, details, ok := strings.Cut(body, ": ")
	if !ok {
		return StreamInfo{}, false
	}
	index := head
	lang := ""
	if beforeBracket, _, hasBracket := strings.Cut(index, "["); hasBracket {
		index = beforeBracket
	}
	if beforeParen, afterParen, hasParen := strings.Cut(head, "("); hasParen {
		if idx, _, hasB := strings.Cut(beforeParen, "["); hasB {
			index = idx
		} else {
			index = beforeParen
		}
		if l, _, closed := strings.Cut(afterParen, ")"); closed {
			lang = l
		}
	}
	codec := strings.TrimSpace(details)
	if first, _, hasComma := strings.Cut(codec, ","); hasComma {
		codec = strings.TrimSpace(first)
	}
	codecWord, _ := splitWordRest(codec)
	return StreamInfo{
		Index:    strings.TrimSpace(index),
		Type:     strings.ToLower(strings.TrimSpace(kind)),
		Codec:    codecWord,
		Details:  strings.TrimSpace(details),
		Language: lang,
	}, true
}

func parseFFMetadata(text string) (map[string]string, []ChapterInfo, error) {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != ";FFMETADATA1" {
		return nil, nil, malformed("ffmetadata output")
	}
	tags := map[string]string{}
	chapters := []ChapterInfo{}
	var cur *ChapterInfo
	for _, rawLine := range lines[1:] {
		line := strings.TrimRight(rawLine, "\r")
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line == "[CHAPTER]" {
			chapters = append(chapters, ChapterInfo{Tags: map[string]string{}})
			cur = &chapters[len(chapters)-1]
			continue
		}
		if line[0] == '[' {
			cur = nil
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		val = unescapeFFMeta(val)
		if cur == nil {
			tags[key] = val
			continue
		}
		switch key {
		case "TIMEBASE":
			cur.TimeBase = val
		case "START":
			cur.Start, _ = strconv.ParseInt(val, 10, 64)
		case "END":
			cur.End, _ = strconv.ParseInt(val, 10, 64)
		default:
			cur.Tags[key] = val
		}
	}
	return tags, chapters, nil
}

func unescapeFFMeta(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func countPrefixLines(text, prefix string) int {
	n := 0
	for line := range strings.SplitSeq(text, "\n") {
		if _, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			n++
		}
	}
	return n
}

func countSubstrLines(text, needle string) int {
	n := 0
	for line := range strings.SplitSeq(text, "\n") {
		if _, _, ok := strings.Cut(line, needle); ok {
			n++
		}
	}
	return n
}
