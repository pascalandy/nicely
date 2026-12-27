package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

var big = binary.BigEndian

type atom struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
	Size   int64  `json:"size"`
}
type movie struct {
	domains map[string][]int64
	layout
	positions map[string]int64
	ids       map[string]string
	atoms     []atom
	tags      map[string][]string
	media     []string
	brands    []string
	padding   int64
	udta      atom
}

func readMovie(path string) (movie, error) {
	m := movie{tags: map[string][]string{}}
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return m, err
	}
	if m.walk(f, 0, st.Size(), "", 0) != nil || len(m.brands) == 0 || !m.has("moov.mvhd") || len(m.media) == 0 || m.normalize(f) != nil {
		return m, ErrInvalid
	}
	return m, nil
}

func (m movie) has(path string) bool {
	for _, a := range m.atoms {
		if a.Path == path {
			return true
		}
	}
	return false
}

func (m *movie) walk(f io.ReaderAt, start, end int64, parent string, depth int) error {
	if depth > 64 || start > end {
		return ErrInvalid
	}
	var head [16]byte
	for pos := start; pos < end; {
		if end-pos < 8 {
			return ErrInvalid
		}
		if _, err := f.ReadAt(head[:8], pos); err != nil {
			return err
		}
		n, h := int64(big.Uint32(head[:])), int64(8)
		switch n {
		case 0:
			n = end - pos
		case 1:
			if end-pos < 16 {
				return ErrInvalid
			}
			if _, err := f.ReadAt(head[8:], pos+8); err != nil {
				return err
			}
			n, h = int64(big.Uint64(head[8:])), 16
		}
		if n < h || n > end-pos {
			return ErrInvalid
		}
		name := strings.ReplaceAll(string(head[4:8]), "\xa9", "©")
		path := name
		if parent != "" {
			path = parent + "." + name
		}
		a := atom{path, pos, n}
		m.atoms = append(m.atoms, a)
		off, last := pos+h, pos+n
		if err := m.index(f, path, off, last); err != nil {
			return err
		}
		section := io.NewSectionReader(f, off, n-h)
		skip, container := containers[name]
		if parent == "moov.udta.meta.ilst" {
			container = true
			skip = 0
		}
		if container {
			if name == "meta" && last-off >= 8 {
				var q [8]byte
				if _, err := f.ReadAt(q[:], off); err != nil {
					return err
				}
				if string(q[4:]) == "hdlr" {
					skip = 0
				}
			}
			if path == "moov.udta" {
				m.udta = a
			}
			if err := m.walk(f, off+skip, last, path, depth+1); err != nil {
				return err
			}
			if path == ilst+"----" {
				delete(m.tags, path+".mean")
				delete(m.tags, path+".name")
			}
		} else if path == "mdat" {
			hash := sha256.New()
			if _, err := io.CopyN(hash, section, n-h); err != nil {
				return err
			}
			m.media = append(m.media, fmt.Sprintf("%x", hash.Sum(nil)))
		} else if name == "free" || name == "skip" {
			m.padding += n
		} else if name == "mvhd" && n-h < 100 {
			return ErrInvalid
		} else if path == "ftyp" || name == "uuid" || name == "ID32" || parent == "moov.udta" || strings.HasPrefix(parent, "moov.udta.meta.ilst.") {
			if n-h > 128<<20 {
				return ErrInvalid
			}
			b, err := io.ReadAll(section)
			if err != nil || int64(len(b)) != n-h {
				return ErrInvalid
			}
			if err = m.record(path, parent, name, b, off); err != nil {
				return err
			}
		}
		pos = last
	}
	return nil
}

var containers = map[string]int64{"moov": 0, "trak": 0, "mdia": 0, "minf": 0, "stbl": 0, "edts": 0, "dinf": 0, "udta": 0, "meta": 4, "ilst": 0, "moof": 0, "traf": 0, "mvex": 0, "mfra": 0, "tref": 0, "sinf": 0, "schi": 0, "stsd": 8, "avc1": 78, "avc3": 78, "hvc1": 78, "hev1": 78}

const ilst = "moov.udta.meta.ilst."

func (m *movie) record(path, parent, name string, b []byte, off int64) error {
	key := path
	switch {
	case path == "ftyp":
		if len(b) < 8 || len(b)%4 != 0 {
			return ErrInvalid
		}
		for i := 0; i < len(b); i += 4 {
			if i != 4 {
				m.brands = append(m.brands, string(b[i:i+4]))
			}
		}
		return nil
	case name == "uuid" && len(b) >= 24 && (big.Uint32(b[20:]) == 88 || big.Uint32(b[20:]) == 1):
		key = path + "=" + strings.ReplaceAll(string(b[16:20]), "\xa9", "©")
		if m.ids == nil {
			m.ids = map[string]string{}
		}
		m.ids[key] = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
		if m.positions == nil {
			m.positions = map[string]int64{}
		}
		m.positions[key] = off + 20
		b = b[20:]
		if b[3] == 1 {
			b = bytes.TrimSuffix(b, []byte{0, 0, 0, 0})
		}
		if b[3] == 88 && (len(b) < 8 || uint64(big.Uint32(b[4:])) > uint64(len(b)-8)) {
			return ErrInvalid
		}
	case name == "ID32" && len(b) >= 16 && string(b[6:9]) == "ID3":
		return m.frames(path, b, off+16)
	case strings.HasPrefix(parent, ilst):
		if parent == ilst+"----" && name == "mean" && len(b) >= 4 {
			if m.domains == nil {
				m.domains = map[string][]int64{}
			}
			d := string(b[4:])
			m.domains[d] = append(m.domains[d], off+4)
		}
		if name == "data" {
			if len(b) < 8 {
				return ErrInvalid
			}
			key = parent
			if parent == ilst+"----" {
				for _, part := range []string{"mean", "name"} {
					k := parent + "." + part
					v := m.tags[k]
					if len(v) == 0 || len(v[len(v)-1]) < 4 {
						return ErrInvalid
					}
					key += ":" + v[len(v)-1][4:]
				}
			}
		}
	}
	m.tags[key] = append(m.tags[key], string(b))
	return nil
}

func (m *movie) frames(path string, b []byte, off int64) error {
	key := path + ":" + fmt.Sprintf("%x", b[4:6]) + ":"
	if b[9] != 4 || b[11] != 0 {
		m.tags[path] = append(m.tags[path], string(b))
		return nil
	}
	b = b[16:]
	for len(b) > 0 && b[0] != 0 {
		if len(b) < 10 {
			return ErrInvalid
		}
		n := 0
		for _, v := range b[4:8] {
			if v > 127 {
				return ErrInvalid
			}
			n = n*128 + int(v)
		}
		if n > len(b)-10 {
			return ErrInvalid
		}
		k := key + string(b[:4])
		m.tags[k] = append(m.tags[k], string(b[8:10+n]))
		if m.positions == nil {
			m.positions = map[string]int64{}
		}
		m.positions[k] = off
		off += int64(10 + n)
		b = b[10+n:]
	}
	return nil
}

func attachment(v string) []byte {
	if len(v) < 8 || big.Uint32([]byte(v[:4])) != 88 {
		return nil
	}
	if fields, data := attachmentFields(v); fields != nil {
		return []byte(data)
	}
	n := int(big.Uint32([]byte(v[4:8])))
	if n > len(v)-8 {
		return nil
	}
	return []byte(v[len(v)-n:])
}

func picture(v string) []byte {
	if len(v) < 6 {
		return nil
	}
	_, rest, ok := bytes.Cut([]byte(v[3:]), []byte{0})
	if !ok || len(rest) < 2 {
		return nil
	}
	_, data, _ := bytes.Cut(rest[1:], []byte{0})
	return data
}

func (m movie) fingerprint() string {
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(m.tags)) {
		for _, v := range m.tags[k] {
			_, _ = fmt.Fprintf(h, "%d:%s%d:%s", len(k), k, len(v), v)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
