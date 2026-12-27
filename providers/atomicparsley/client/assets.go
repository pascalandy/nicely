package client

import (
	"slices"
	"strings"
)

func languageOffset(key string) int {
	if !strings.HasPrefix(key, "moov.udta.") {
		return 0
	}
	atom := strings.TrimPrefix(key, "moov.udta.")
	switch atom {
	case "rtng":
		return 12
	case "clsf":
		return 10
	case "yrrc":
		return 0
	}
	for _, name := range assets {
		if atom == name {
			return 4
		}
	}
	return 0
}

func language(key, v string) string {
	i := languageOffset(key)
	if i == 0 || len(v) < i+2 {
		return ""
	}
	code := big.Uint16([]byte(v[i : i+2]))
	return string([]byte{byte(code>>10&31) + 96, byte(code>>5&31) + 96, byte(code&31) + 96})
}

func (p *edit) removeAsset(key, lang string) error {
	var kept []string
	old := p.want[key]
	for _, v := range old {
		code := language(key, v)
		if code == "" || lang != "" && code != lang {
			kept = append(kept, v)
			continue
		}
		p.add("--manualAtomRemove", key+":lang="+code)
	}
	if len(kept) == len(old) {
		return ErrInvalid
	}
	if len(kept) == 0 {
		delete(p.want, key)
	} else {
		p.want[key] = kept
	}
	return nil
}

// A localized asset can move relative to its translations during a rewrite.
func sameTags(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, v := range a {
		w, ok := b[key]
		if !ok {
			return false
		}
		if languageOffset(key) > 0 && len(v) > 1 {
			v = slices.Sorted(slices.Values(v))
			w = slices.Sorted(slices.Values(w))
		}
		if !slices.Equal(v, w) {
			return false
		}
	}
	return true
}
