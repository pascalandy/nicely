package client

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var token = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func decode(op, arg, text string) (Result, bool) {
	r := Result{text, len(text)}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return r, false
	}
	switch op {
	case "media":
		var rows []struct{ Name, Mime, Hex string }
		if json.Unmarshal([]byte(text), &rows) != nil || rows == nil {
			return r, false
		}
		r.Bytes = 0
		for _, item := range rows {
			data, err := hex.DecodeString(item.Hex)
			if err != nil || !safeName(item.Name) || item.Mime == "" {
				return r, false
			}
			r.Bytes += len(data)
		}
	case "lua":
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return r, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	case "style":
		var style struct {
			Styles map[string]any `json:"text-styles"`
		}
		return r, json.Unmarshal([]byte(text), &style) == nil && len(style.Styles) > 0
	case "arguments":
		return r, text == "-\n"+arg+"\n"
	case "inputs", "outputs", "extensions", "styles", "languages":
		if !strings.HasSuffix(text, "\n") {
			return r, false
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
			if op == "extensions" {
				if len(line) < 2 || (line[0] != '+' && line[0] != '-') {
					return r, false
				}
				line = line[1:]
			}
			if !token.MatchString(line) {
				return r, false
			}
		}
	case "data", "template":
		return r, strings.TrimSpace(text) != ""
	}
	return r, true
}
