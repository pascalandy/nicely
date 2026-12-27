package client

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

type Invalid struct{ Reason, Flag, Value string }

func (e *Invalid) Error() string       { return e.Reason }
func (e *Invalid) Unwrap() error       { return ErrInvalid }
func issue(reason, value string) error { return &Invalid{Reason: reason, Value: value} }
func bad(flag, value string) error     { return &Invalid{Reason: "flag", Flag: flag, Value: value} }

func (m movie) supported(op string, c provider.Call) error {
	b := m.brands[0]
	if b == "qt  " {
		return issue("quicktime", b)
	}
	if len(c.Args) > 1 && m.has("moof") {
		return issue("fragmented", "")
	}
	three := false
	itunes := false
	switch b {
	case "MSNV", "M4A ", "M4B ", "M4P ", "M4V ", "M4VH", "M4VP", "dash", "f4v ", "mp42", "mp41", "isom", "iso2", "avc1":
		itunes = true
	case "3g2a", "3g2b", "3gp4", "3gp5", "3gp6", "3gr6", "3gs6", "3ge6", "3gg6", "3gp7", "3gr7", "3gs7", "3ge7", "3gg7", "kddi", "mmp4":
		three = true
	case "mjp2", "mj2s":
	default:
		return issue("brand", b)
	}
	switch op {
	case "set", "clear-art", "clear":
		if !itunes {
			if op != "set" {
				return issue("itunes", b)
			}
			for name := range fields {
				if name != "uuid" && name != "information" && name != "url" && name != "tagtime" && len(values(c, name)) > 0 {
					return issue("itunes", b)
				}
			}
		}
	case "set-3gp":
		if !three {
			return issue("threegp", b)
		}
	case "set-id3":
		if (!three || !strings.HasSuffix(b, "7")) && !slices.Contains(m.brands[1:], "mp42") && !slices.Contains(m.brands[1:], "iso2") {
			return issue("id3", b)
		}
	case "ipod":
		if !m.inRange {
			return issue("size", b)
		}
		if !m.eligible {
			return issue("profile", b)
		}
	}
	return nil
}

func limited(name, v string) bool {
	switch name {
	case "lyrics", "lyrics-file", "long-description", "store-description", "tag", "uuid", "information", "url", "artwork", "podcast-guid", "podcast-url":
		return false
	case "sort-order":
		_, v, _ = strings.Cut(v, "=")
	}
	return utf8.RuneCountInString(v) > 255
}
