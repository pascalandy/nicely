package client

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// AtomicParsley drops UFID data and POPM counters. Its MCDI reader expects a
// physical CD drive. Reserve equal space with an unused text frame, then encode
// these binary frames without shifting any media offsets or container sizes.
type replacement struct{ frame, body string }

func (p *edit) reserve(code, lang, id, body string, requested map[string]bool) error {
	if len(body) < 2 || len(body) > 65536 {
		return ErrInvalid
	}
	prefix := fmt.Sprintf("moov.meta.ID32:%x:", code)
	carrier := p.carrier(prefix, requested)
	if carrier == "" {
		return ErrInvalid
	}
	p.add("--ID3Tag", carrier, strings.Repeat("x", len(body)-1), "lang="+lang)
	p.replacements[prefix+carrier] = replacement{id, body}
	return nil
}

// Use ordinary text fields. Some other T frames interpret numbers or genres.
func (p *edit) carrier(prefix string, requested map[string]bool) string {
	for _, id := range strings.Fields("TALB TCOM TIT1 TIT2 TIT3 TPE1 TPE2 TPE3 TPE4 TEXT TENC TOAL TOLY TOPE TOWN TPUB TRSN TRSO TSOA TSOP TSOT TSSE TSST") {
		if !requested[id] && len(p.want[prefix+id]) == 0 {
			requested[id] = true
			return id
		}
	}
	return ""
}

func (p *edit) encodeFrames(path string, m movie) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for key, r := range p.replacements {
		got := m.tags[key]
		if len(got) != 1 || got[0] != "\x00\x00\x03"+strings.Repeat("x", len(r.body)-1) {
			return errUnverified
		}
		offset, ok := m.positions[key]
		if !ok {
			return errUnverified
		}
		if _, err = f.WriteAt([]byte(r.frame), offset); err != nil {
			return err
		}
		if _, err = f.WriteAt([]byte(r.body), offset+10); err != nil {
			return err
		}
	}
	return nil
}

// AtomicParsley can rewrite unrelated binary frame bodies when editing ID32.
// Substitute equal-length text in a private input and restore the exact bytes
// after the edit. Clear the old slot of any frame the caller replaces.
func (p *edit) protectFrames(code, lang string, requested map[string]bool) error {
	prefix := fmt.Sprintf("moov.meta.ID32:%x:", code)
	p.mask = map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(p.want)) {
		id, ok := strings.CutPrefix(key, prefix)
		if !ok || len(id) != 4 {
			continue
		}
		if !requested[id] && id[0] == 'T' && id != "TXXX" {
			continue
		}
		old := p.want[key]
		if len(old) != 1 || len(old[0]) < 4 || old[0][:2] != "\x00\x00" {
			return ErrInvalid
		}
		carrier := p.carrier(prefix, requested)
		if carrier == "" {
			return ErrInvalid
		}
		p.mask[key] = carrier
		if requested[id] {
			p.add("--ID3Tag", carrier, "", "lang="+lang)
		} else {
			p.replacements[prefix+carrier] = replacement{id, old[0][2:]}
		}
	}
	return nil
}

func (p *edit) maskFrames(input, path string, m movie) error {
	src, err := os.Open(input)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()
	if _, err = io.Copy(dst, src); err != nil {
		return err
	}
	for key, id := range p.mask {
		pos, ok := m.positions[key]
		if !ok {
			return errUnverified
		}
		if _, err = dst.WriteAt([]byte(id), pos); err != nil {
			return err
		}
		value := m.tags[key][0]
		if _, err = dst.WriteAt([]byte("\x03"+strings.Repeat("x", len(value)-3)), pos+10); err != nil {
			return err
		}
	}
	return nil
}
