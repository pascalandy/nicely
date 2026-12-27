package client

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

func (r *Result) inspect(op, input string, m movie, run func(...string) (string, error)) error {
	r.Data["kind"] = op
	var err error
	switch op {
	case "list":
		r.Report, err = run(lists[input])
		if err != nil {
			return err
		}
		rows := entries(input, r.Report)
		if len(rows) == 0 {
			return errUnverified
		}
		r.Data["kind"] = input
		r.Data["entries"] = rows
		r.Data["count"] = len(rows)
	case "tree":
		r.Data["atoms"] = m.atoms
		r.Data["count"] = len(m.atoms)
		r.Report, err = run(platform.FileArg(input), "--test")
		if err == nil && !strings.Contains(r.Report, "Total size:") {
			return errUnverified
		}
	case "show":
		report, e := run(platform.FileArg(input), "--brands")
		if e != nil {
			return e
		}
		_, s, ok := strings.Cut(report, "Tagging schemes available:")
		if !ok {
			return errUnverified
		}
		schemes := strings.Split(strings.TrimSpace(s), "\n")
		for i := range schemes {
			schemes[i] = strings.TrimSpace(schemes[i])
		}
		tags := []map[string]any{}
		pics := 0
		for _, k := range slices.Sorted(maps.Keys(m.tags)) {
			for _, v := range m.tags[k] {
				if k == ilst+"covr" || strings.HasSuffix(k, ":APIC") {
					pics++
				}
				tag := map[string]any{"atom": k, "value": display(k, v)}
				if lang := language(k, v); lang != "" {
					tag["language"] = lang
				}
				tags = append(tags, tag)
			}
		}
		r.Data["brands"] = m.brands
		r.Data["schemes"] = schemes
		r.Data["tags"] = tags
		r.Data["count"] = len(tags)
		r.Data["pictures"] = pics
		var text strings.Builder
		text.WriteString(report)
		for _, tag := range tags {
			_, _ = fmt.Fprintf(&text, "\n%s = %v", tag["atom"], tag["value"])
		}
		r.Report = text.String()
	}
	return err
}

func display(k, v string) any {
	if strings.HasPrefix(k, ilst) && len(v) >= 8 {
		typ := big.Uint32([]byte(v[:4]))
		v = v[8:]
		if typ == 21 || k == ilst+"gnre" {
			var n uint64
			for _, b := range []byte(v) {
				n = n<<8 | uint64(b)
			}
			return n
		}
		if (k == ilst+"trkn" || k == ilst+"disk") && len(v) >= 6 {
			return fmt.Sprintf("%d/%d", big.Uint16([]byte(v[2:4])), big.Uint16([]byte(v[4:6])))
		}
	} else if strings.HasPrefix(k, uuid) && len(v) >= 4 {
		if fields, _ := attachmentFields(v); fields != nil {
			return fields
		}
		if data := attachment(v); data != nil {
			return fmt.Sprintf("%d bytes", len(data))
		}
		v = v[4:]
	} else if strings.Contains(k, "ID32:") && len(v) >= 3 {
		return frameValue(k, v[2:])
	} else if strings.HasPrefix(k, "moov.udta.") && len(v) >= 6 {
		if k == "moov.udta.yrrc" {
			return big.Uint16([]byte(v[4:6]))
		}
		if i := languageOffset(k); i > 0 && len(v) >= i+2 {
			v = v[i+2:]
			if k == "moov.udta.kywd" {
				return keywords(v)
			}
			v, _, _ = strings.Cut(v, "\x00")
		}
	}
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
		return fmt.Sprintf("%d bytes", len(v))
	}
	return v
}

func entries(kind, s string) []map[string]string {
	var rows []map[string]string
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		code, value, ok := strings.Cut(line, " ")
		switch kind {
		case "ratings":
			if contentRating(line) == "" {
				continue
			}
			code, value = line, contentRating(line)
		case "id3frames":
			if len(code) != 4 || !strings.Contains(frameIDs, " "+code+" ") {
				continue
			}
			_, value, _ = strings.Cut(line, "|")
		case "language":
			if len(code) != 3 && len(code) != 7 || !strings.Contains(line, "...") {
				continue
			}
			_, value, _ = strings.Cut(line, "...")
		case "imagetype":
			if !strings.HasPrefix(code, "0x") {
				continue
			}
		default:
			if !ok || !strings.HasPrefix(code, "(") {
				continue
			}
			code = strings.Trim(code, "(.)")
		}
		rows = append(rows, map[string]string{"code": code, "value": strings.Trim(strings.TrimSpace(value), "\"")})
	}
	return rows
}

func keywords(v string) string {
	var words []string
	if len(v) > 0 {
		v = v[1:]
	}
	for len(v) > 0 {
		n := int(v[0])
		if n == 0 || n >= len(v) {
			break
		}
		words = append(words, strings.TrimSuffix(v[1:n+1], "\x00"))
		v = v[n+1:]
	}
	return strings.Join(words, ",")
}

func frameValue(key, v string) any {
	id := key[len(key)-4:]
	switch id {
	case "UFID", "POPM", "GRID", "PRIV":
		owner, data, _ := strings.Cut(v, "\x00")
		if id == "POPM" && len(data) > 0 {
			result := map[string]any{"owner": owner, "rating": data[0]}
			if len(data) == 5 {
				result["counter"] = big.Uint32([]byte(data[1:]))
			}
			return result
		}
		if id == "GRID" && len(data) > 0 {
			return map[string]any{"owner": owner, "group": data[0], "data": data[1:]}
		}
		return map[string]any{"owner": owner, "data": data}
	case "PCNT":
		if len(v) == 4 {
			return big.Uint32([]byte(v))
		}
	case "APIC", "GEOB":
		mime, _, _ := strings.Cut(v[1:], "\x00")
		return map[string]any{"mime": mime, "bytes": len(v)}
	case "TXXX", "WXXX", "COMM", "USLT":
		_, value, _ := strings.Cut(v, "\x00")
		return value
	}
	if id[0] == 'T' || id == "SIGN" {
		return v[1:]
	}
	if !utf8.ValidString(v) {
		return fmt.Sprintf("%d bytes", len(v))
	}
	return v
}
