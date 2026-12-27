package client

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

var stiks = map[string]int{"Home Video": 0, "Normal": 1, "Audiobook": 2, "Whacked Bookmark": 5, "Music Video": 6, "Movie": 9, "Short Film": 9, "TV Show": 10, "Booklet": 11}

func number(s string, size int) (string, error) {
	n, err := strconv.ParseUint(s, 10, size*8)
	if err != nil {
		return "", ErrInvalid
	}
	return string(big.AppendUint32(nil, uint32(n))[4-size:]), nil
}

func contentRating(s string) string {
	for scheme, values := range map[string]string{"mpaa": "G PG PG-13 R NC-17 Unrated", "us-tv": "TV-Y TV-Y7 TV-G TV-PG TV-14 TV-MA"} {
		for i, v := range strings.Fields(values) {
			if v == s {
				return scheme + "|" + strings.ToUpper(v) + "|" + strconv.Itoa(100*(i+1)) + "|"
			}
		}
	}
	return ""
}

func (p *edit) itunes(c provider.Call) error {
	if c.Flags["lyrics"] != "" && c.Flags["lyrics-file"] != "" || c.Flags["domain"] != "" && len(values(c, "tag")) == 0 {
		return issue("combination", "")
	}
	domain := p.tagDomain(c.Flags["domain"], values(c, "tag"))
	seen := map[string]bool{}
	for name, f := range fields {
		for _, v := range values(c, name) {
			p.flag = name
			p.value = v
			if limited(name, v) {
				return &Invalid{Reason: "length", Flag: name}
			}
			if v == "" || !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
				return ErrInvalid
			}
			key, value, kind := ilst+f.atom, v, 1
			args := []string{f.option, v}
			var err error
			switch name {
			case "artwork", "lyrics-file":
				value, err = load(v, c.Args[1])
				args[1] = platform.FileArg(v)
				if name == "lyrics-file" {
					value = strings.NewReplacer("\r\n", "\r", "\n", "\r").Replace(value)
				}
				if name == "artwork" {
					kind = imageType(value)
					if kind == 0 {
						return ErrInvalid
					}
				} else if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
					return ErrInvalid
				}
			case "genre":
				delete(p.want, ilst+"gnre")
				delete(p.want, ilst+"©gen")
				if n := genres[v]; n != 0 {
					key, kind, value = ilst+"gnre", 0, string(big.AppendUint16(nil, uint16(n)))
				}
			case "track-number", "disk":
				a, b, ok := strings.Cut(v, "/")
				if !ok {
					b = "0"
				}
				i, e := number(a, 2)
				if e != nil {
					return e
				}
				j, e := number(b, 2)
				if e != nil {
					return e
				}
				kind, value = 0, "\x00\x00"+i+j
				if name == "track-number" {
					value += "\x00\x00"
				}
			case "compilation", "podcast-flag", "gapless":
				if v != "true" && v != "false" {
					return ErrInvalid
				}
				kind, value = 21, "\x01"
				if v == "false" {
					value = ""
				}
			case "stik":
				n, ok := stiks[v]
				kind = 21
				value = string([]byte{byte(n)})
				if v == "remove" {
					value = ""
				} else if strings.HasPrefix(v, "value=") {
					value, err = number(v[6:], 1)
				} else if !ok {
					return ErrInvalid
				}
			case "advisory":
				kind = 21
				switch v {
				case "clean":
					value = "\x02"
				case "explicit":
					value = "\x04"
				case "remove":
					value = ""
				default:
					return ErrInvalid
				}
			case "hdvideo":
				kind = 21
				switch v {
				case "true", "1":
					value = "\x01"
				case "2":
					value = "\x02"
				case "0", "false":
					value = ""
				default:
					return ErrInvalid
				}
			case "bpm":
				kind = 21
				value, err = number(v, 2)
				if value == "\x00\x00" {
					return ErrInvalid
				}
			case "cn-id", "ge-id", "tv-season-number", "tv-episode-number":
				kind = 21
				value, err = number(v, 4)
			case "podcast-guid", "podcast-url":
				kind = 0
			case "year", "purchase-date":
				if v != "timestamp" || name == "year" {
					_, err = time.Parse(time.RFC3339, v)
					if name == "year" && len(v) == 4 {
						_, err = number(v, 2)
					}
				}
			case "content-rating":
				key, value = ratingKey, contentRating(v)
				if value == "" {
					return ErrInvalid
				}
			case "sort-order", "tag", "uuid":
				a, b, ok := strings.Cut(v, "=")
				if !ok || a == "" || b == "" {
					return ErrInvalid
				}
				value = b
				switch name {
				case "sort-order":
					if sorts[a] == "" {
						return ErrInvalid
					}
					key = ilst + sorts[a]
					args = []string{f.option, a, b}
				case "tag":
					d := c.Flags["domain"]
					if d == "" || strings.ContainsAny(d+a, ":\x00") {
						return ErrInvalid
					}
					key = ilst + "----:" + d + ":" + a
					if !seen[key] {
						if len(p.want[key]) > 0 {
							p.add(f.option, "", "name="+a, "domain="+d)
						}
						delete(p.want, key)
						seen[key] = true
					}
					args = []string{f.option, b, "name=" + a, "domain=" + domain}
				case "uuid":
					if !validName(a) {
						return ErrInvalid
					}
					key = uuid + a
					args = []string{f.option, a, "text", b}
				}
			case "information", "tagtime", "url":
				if name == "tagtime" && v != "timestamp" {
					return ErrInvalid
				}
				key = uuid + f.atom
			}
			if err != nil {
				return err
			}
			if id := p.ids[key]; id != "" {
				p.add("--manualAtomRemove", uuid+id)
			}
			p.add(args...)
			if value == "" {
				delete(p.want, key)
				continue
			}
			data := string(big.AppendUint32(nil, uint32(kind)))
			if !strings.HasPrefix(key, uuid) {
				data += "\x00\x00\x00\x00"
			}
			if name == "artwork" || name == "tag" {
				p.want[key] = append(p.want[key], data+value)
			} else {
				p.put(key, data+value)
			}
		}
	}
	return nil
}

func imageType(v string) int {
	if strings.HasPrefix(v, "\x89PNG\r\n\x1a\n") && strings.HasSuffix(v, "IEND\xaeB\x60\x82") {
		return 14
	}
	if strings.HasPrefix(v, "\xff\xd8\xff") && strings.HasSuffix(v, "\xff\xd9") {
		return 13
	}
	return 0
}
