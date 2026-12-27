package client

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	uuid      = "moov.udta.meta.uuid="
	ratingKey = ilst + "----:com.apple.iTunes:iTunEXTC"
)

var sorts = map[string]string{"artist": "soar", "albumartist": "soaa", "name": "sonm", "album": "soal", "composer": "soco", "show": "sosn"}

type edit struct {
	temporaryDomain string
	mask            map[string]string
	ids             map[string]string
	flag, value     string
	replacements    map[string]replacement
	args            []string
	want            map[string][]string
	file            []byte
	start           time.Time
}

func (p *edit) add(a ...string)       { p.args = append(p.args, a...) }
func (p *edit) put(key, value string) { p.want[key] = []string{value} }
func values(c provider.Call, k string) []string {
	if v := c.Lists[k]; len(v) > 0 {
		return v
	}
	if v, ok := c.Flags[k]; ok && v != "" {
		return []string{v}
	}
	return nil
}

func validName(v string) bool {
	return len(v) == 4 && !strings.ContainsAny(v, "./\\:") && strings.Trim(v, "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz_-") == "" && !strings.HasPrefix(v, "-")
}

func load(path, dest string) (string, error) {
	if platform.CheckRegularInput(path) != nil || platform.CheckDistinctPaths(path, dest) != nil {
		return "", ErrInvalid
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 || st.Size() > 128<<20 {
		return "", ErrInvalid
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

func prepare(c provider.Call, op string, m movie) (*edit, error) {
	p := &edit{ids: m.ids, want: maps.Clone(m.tags), start: time.Now()}
	for _, v := range c.Flags {
		if strings.ContainsRune(v, 0) {
			return nil, ErrInvalid
		}
	}
	var err error
	switch op {
	case "set":
		err = p.itunes(c)
	case "set-3gp", "set-iso", "set-id3":
		err = p.localized(c, op)
	case "delete":
		for _, v := range values(c, "tag") {
			key := ilst + fields[v].atom
			switch {
			case strings.HasPrefix(v, "sort-order="):
				key = ilst + sorts[strings.TrimPrefix(v, "sort-order=")]
			case strings.HasPrefix(v, "tag="):
				key = ilst + "----:" + c.Flags["domain"] + ":" + strings.TrimPrefix(v, "tag=")
			case strings.HasPrefix(v, "uuid="):
				key = uuid + strings.TrimPrefix(v, "uuid=")
			case v == "tagtime" || v == "information" || v == "url":
				key = uuid + fields[v].atom
			case v == "genre" && len(p.want[ilst+"gnre"]) > 0:
				key = ilst + "gnre"
			case v == "content-rating":
				key = ratingKey
			}
			if err = p.remove(key, m); err != nil {
				return nil, issue("missing-tag", v)
			}
		}
	case "remove":
		path := strings.TrimSuffix(c.Args[2], ".data")
		if name, ok := strings.CutPrefix(path, ilst+"----.name:["); ok && strings.HasSuffix(name, "]") {
			for key := range p.want {
				if strings.HasPrefix(key, ilst+"----:") && strings.HasSuffix(key, ":"+strings.TrimSuffix(name, "]")) {
					path = key
					break
				}
			}
		}
		if p.remove(path, m) != nil {
			return nil, issue("missing-atom", path)
		}
	case "compact":
		if m.padding == 0 {
			return nil, issue("unchanged", op)
		}
		p.add("--freefree", "1")
	case "ipod":
		p.add("--DeepScan", "--iPod-uuid", "1200")
		p.put("moov.trak.mdia.minf.stbl.stsd.avc1.uuid", "\x6b\x68\x40\xf2\x5f\x24\x4f\xc5\xba\x39\xa5\x1b\xcf\x03\x23\xf3\x00\x00\x00\x01")
	case "clear":
		p.add("--metaEnema")
		for k := range p.want {
			if strings.HasPrefix(k, ilst) {
				delete(p.want, k)
			}
		}
	case "clean":
		p.add("--foobar2000Enema")
		delete(p.want, "moov.udta.tags")
	case "clear-art":
		p.add("--artwork", "REMOVE_ALL")
		delete(p.want, ilst+"covr")
	case "embed":
		name, path := c.Flags["name"], c.Args[2]
		if !validName(name) {
			return nil, bad("name", name)
		}
		if len(filepath.Ext(path)) < 2 {
			return nil, issue("attachment", path)
		}
		data, e := load(path, c.Args[1])
		if e != nil {
			return nil, issue("attachment", path)
		}
		if id := m.ids[uuid+name]; id != "" {
			p.add("--manualAtomRemove", uuid+id)
		}
		p.add("--meta-uuid", name, "file", platform.FileArg(path))
		if v := c.Flags["type"]; v != "" {
			if !strings.Contains(v, "/") {
				return nil, bad("type", v)
			}
			p.add("mime-type=" + v)
		}
		if v := c.Flags["description"]; v != "" {
			p.add("description=" + v)
		}
		if len(filepath.Ext(path)) > 254 || len(c.Flags["type"]) > 254 {
			return nil, issue("attachment", path)
		}
		p.put(uuid+name, attachmentHeader(c.Flags["description"], filepath.Ext(path), c.Flags["type"], len(data))+data)
	default:
		if op == "extract-file" && !validName(c.Flags["name"]) {
			return nil, bad("name", c.Flags["name"])
		}
		p.file, err = m.extract(c, op)
		if err != nil {
			return nil, issue("missing-"+op, c.Flags["name"])
		}
	}
	if err != nil {
		var problem *Invalid
		if errors.As(err, &problem) {
			return nil, err
		}
		if p.flag != "" {
			return nil, bad(p.flag, p.value)
		}
		return nil, err
	}
	if len(p.args) == 0 && p.file == nil {
		return nil, issue("empty", op)
	}
	if p.file == nil && op != "compact" && sameTags(p.want, m.tags) {
		return nil, issue("unchanged", op)
	}
	return p, nil
}

func (p *edit) remove(key string, m movie) error {
	base, lang, _ := strings.Cut(key, ":lang=")
	if languageOffset(base) > 0 {
		return p.removeAsset(base, lang)
	}
	if len(p.want[key]) == 0 || !strings.HasPrefix(key, "moov.udta.") {
		return ErrInvalid
	}
	path := key
	if strings.HasPrefix(key, ilst+"----:") {
		domain, name, _ := strings.Cut(strings.TrimPrefix(key, ilst+"----:"), ":")
		p.add("--rDNSatom", "", "name="+name, "domain="+domain)
		delete(p.want, key)
		return nil
	}
	if strings.HasPrefix(key, uuid) {
		p.add("--manualAtomRemove", uuid+m.ids[key])
	} else {
		p.add("--manualAtomRemove", path)
	}
	delete(p.want, key)
	return nil
}

func (p *edit) verify(_ provider.Call, op string, before, after movie) error {
	if before.tracks != after.tracks || before.chunks != after.chunks || !slices.Equal(before.media, after.media) || op == "compact" && after.padding != 0 {
		return errUnverified
	}
	for _, k := range []string{uuid + "tdtg", ilst + "purd"} {
		if v := p.want[k]; len(v) == 1 && strings.HasSuffix(v[0], "timestamp") && len(after.tags[k]) == 1 {
			prefix := strings.TrimSuffix(v[0], "timestamp")
			s, ok := strings.CutPrefix(after.tags[k][0], prefix)
			t, e := time.Parse(time.RFC3339, s)
			if ok && e == nil && !t.Before(p.start.Truncate(time.Second)) && !t.After(time.Now()) {
				p.want[k] = after.tags[k]
			}
		}
	}
	if !sameTags(p.want, after.tags) {
		return fmt.Errorf("%w: metadata mismatch", errUnverified)
	}
	return nil
}
