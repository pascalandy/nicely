package client

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

var assets = map[string]string{"title": "titl", "author": "auth", "performer": "perf", "genre": "gnre", "description": "dscp", "copyright": "cprt", "album": "albm", "year": "yrrc", "rating": "rtng", "classification": "clsf", "keyword": "kywd", "location": "loci"}

func (p *edit) localized(c provider.Call, op string) error {
	lang := c.Flags["language"]
	if lang == "" {
		lang = "eng"
	}
	if len(lang) != 3 || !strings.Contains(languages, " "+lang+" ") {
		return bad("language", lang)
	}
	packed := uint16(0)
	for _, r := range lang {
		packed = packed<<5 | uint16(r-96)
	}
	code := string(big.AppendUint16(nil, packed))
	if op == "set-id3" {
		return p.id3(c, lang, code)
	}
	for name, atom := range assets {
		vals := values(c, name)
		if len(vals) == 0 {
			continue
		}
		v := strings.Join(vals, ",")
		p.flag, p.value = name, v
		flag := "--3gp-" + name
		if op == "set-iso" {
			flag = "--ISO-copyright"
		}
		key := "moov.udta." + atom
		prefix := "\x00\x00\x00\x00"
		suffix := "\x00"
		if name == "year" {
			n, err := number(v, 2)
			if err != nil || len(v) != 4 {
				return ErrInvalid
			}
			p.add(flag, v)
			p.put(key, prefix+n)
			continue
		}
		if name == "keyword" {
			words := strings.Split(v, ",")
			if len(words) > 255 {
				return ErrInvalid
			}
			p.add(flag, "keywords="+v)
			v = string([]byte{byte(len(words))})
			suffix = ""
			for _, s := range words {
				if len(s) == 0 || len(s) > 254 {
					return ErrInvalid
				}
				v += string([]byte{byte(len(s) + 1)}) + s + "\x00"
			}
		} else {
			p.add(flag, v)
		}
		p.add("lang=" + lang)
		switch name {
		case "rating", "classification":
			entity := c.Flags["entity"]
			if entity == "" {
				entity = "NONE"
			}
			if len(entity) != 4 {
				return bad("entity", entity)
			}
			prefix += entity
			p.add("entity=" + entity)
			if name == "rating" {
				criteria := c.Flags["criteria"]
				if criteria == "" {
					criteria = "NONE"
				}
				if len(criteria) != 4 {
					return bad("criteria", criteria)
				}
				p.add("criteria=" + criteria)
				prefix += criteria
			} else {
				index := c.Flags["index"]
				if index == "" {
					index = "0"
				}
				p.flag, p.value = "index", index
				n, e := number(index, 2)
				if e != nil {
					return e
				}
				prefix += n
				p.add("index=" + index)
			}
		case "album":
			if t := c.Flags["track"]; t != "" {
				p.flag, p.value = "track", t
				n, e := number(t, 1)
				if e != nil || n == "\x00" {
					return ErrInvalid
				}
				suffix += n
				p.add("trknum=" + t)
			}
		case "location":
			location, e := p.location(c.Flags)
			if e != nil {
				return e
			}
			suffix += location
		}
		old := p.want[key]
		var keep []string
		for _, s := range old {
			if len(s) < len(prefix)+2 || s[len(prefix):len(prefix)+2] != code {
				keep = append(keep, s)
			}
		}
		p.want[key] = append(keep, prefix+code+v+suffix)
	}
	return nil
}

func (p *edit) id3(c provider.Call, lang, code string) error {
	desc := c.Flags["description"]
	data := c.Flags["data"]
	requested := map[string]bool{}
	p.replacements = map[string]replacement{}
	for _, frame := range values(c, "frame") {
		p.flag, p.value = "frame", frame
		id, _, _ := strings.Cut(frame, "=")
		if requested[id] {
			return ErrInvalid
		}
		requested[id] = true
	}
	if len(requested) == 0 {
		return issue("empty", "set-id3")
	}
	if err := p.protectFrames(code, lang, requested); err != nil {
		return err
	}
	for _, frame := range values(c, "frame") {
		p.flag, p.value = "frame", frame
		id, v, ok := strings.Cut(frame, "=")
		if !ok || len(id) != 4 || !strings.Contains(frameIDs, " "+id+" ") || v == "" {
			return ErrInvalid
		}

		mime := c.Flags["type"]
		arg := v
		value := "\x03" + v
		extra := []string{"lang=" + lang}
		if desc != "" {
			extra = append(extra, "desc="+desc)
		}
		if id[0] == 'W' {
			value = v
		}
		switch id {
		case "APIC", "MCDI", "GEOB":
			b, e := load(v, c.Args[1])
			if e != nil {
				return e
			}
			arg = platform.FileArg(v)
			value = b
			switch id {
			case "APIC":
				typ := imageType(b)
				if typ == 0 {
					return ErrInvalid
				}
				if mime == "" {
					mime = map[int]string{13: "image/jpeg", 14: "image/png"}[typ]
				}
				image := "\x00"
				if s := c.Flags["image-type"]; s != "" {
					p.flag, p.value = "image-type", s
					n, e := strconv.ParseUint(s, 0, 8)
					if e != nil || n > 20 {
						return ErrInvalid
					}
					image = string([]byte{byte(n)})
					extra = append(extra, fmt.Sprintf("imagetype=0x%02x", n))
				}
				value = "\x03" + mime + "\x00" + image + desc + "\x00" + b
			case "GEOB":
				if mime == "" {
					mime = "application/octet-stream"
				}
				filename := c.Flags["filename"]
				if filename != "" {
					extra = append(extra, "filename="+filename)
				}
				value = "\x03" + mime + "\x00" + filename + "\x00" + desc + "\x00" + b
			}
			if mime != "" {
				extra = append(extra, "mimetype="+mime)
			}
		case "COMM", "USLT":
			value = "\x03" + lang + desc + "\x00" + v
		case "TXXX", "WXXX":
			value = "\x03" + desc + "\x00" + v
		case "PCNT":
			n, e := number(v, 4)
			if e != nil {
				return e
			}
			value = n
		case "UFID":
			u := c.Flags["owner-id"]
			if u == "" {
				return bad("owner-id", u)
			}
			extra = append(extra, "uniqueID="+u)
			value = v + "\x00" + u
		case "PRIV":
			if data == "" {
				return bad("data", data)
			}
			extra = append(extra, "data="+data)
			value = v + "\x00" + data
		case "SIGN", "GRID":
			g := c.Flags["group"]
			p.flag, p.value = "group", g
			n, e := number(g, 1)
			if e != nil || n[0] < 128 || n[0] > 240 {
				return ErrInvalid
			}
			extra = append(extra, fmt.Sprintf("groupsymbol=0x%02x", n[0]))
			value = n + v
			if id == "GRID" {
				value = v + "\x00" + n + data
				if data != "" {
					extra = append(extra, "data="+data)
				}
			}
		case "POPM":
			r := c.Flags["rating"]
			p.flag, p.value = "rating", r
			n, e := number(r, 1)
			if e != nil || n == "\x00" {
				return ErrInvalid
			}
			value = v + "\x00" + n
			extra = append(extra, "rating="+r)
			if count := c.Flags["counter"]; count != "" {
				p.flag, p.value = "counter", count
				b, e := number(count, 4)
				if e != nil {
					return e
				}
				value += b
				extra = append(extra, "counter="+count)
			}
		}
		if id == "UFID" || id == "GRID" || id == "SIGN" || id == "MCDI" || id == "POPM" && c.Flags["counter"] != "" {
			if err := p.reserve(code, lang, id, value, requested); err != nil {
				return err
			}
		} else {
			p.add("--ID3Tag", id, arg)
			p.add(extra...)
		}
		p.put(fmt.Sprintf("moov.meta.ID32:%x:%s", code, id), "\x00\x00"+value)
	}
	return nil
}
