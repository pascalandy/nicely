package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Validate the private copy. sdcv can silently skip a malformed book even
// when another book in the same directory returns matches.
func validBook(ctx context.Context, base string) bool {
	raw, err := os.ReadFile(base + ".ifo")
	if err != nil || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if len(lines) < 2 || lines[0] != "StarDict's dict ifo file" || !strings.HasPrefix(lines[1], "version=") {
		return false
	}
	fields := map[string]string{}
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if _, seen := fields[k]; !ok || k == "" || seen {
			return false
		}
		fields[k] = v
	}
	if fields["version"] != "2.4.2" && fields["version"] != "3.0.0" || strings.TrimSpace(fields["bookname"]) == "" {
		return false
	}
	// sdcv 0.5.5 reads only 32-bit index offsets.
	if bits, set := fields["idxoffsetbits"]; set && bits != "32" {
		return false
	}
	words, err := strconv.ParseUint(fields["wordcount"], 10, 32)
	if err != nil || words == 0 {
		return false
	}
	size, err := strconv.ParseUint(fields["idxfilesize"], 10, 63)
	if err != nil || size == 0 {
		return false
	}
	var aliases uint64
	if n, set := fields["synwordcount"]; set {
		aliases, err = strconv.ParseUint(n, 10, 32)
		if err != nil {
			return false
		}
	}
	if !expand(base+".idx", ".gz") || !expand(base+".dict", ".dz") {
		return false
	}
	idx, err := os.ReadFile(base + ".idx")
	if err != nil || uint64(len(idx)) != size {
		return false
	}
	data, err := os.Open(base + ".dict")
	if err != nil {
		return false
	}
	defer func() { _ = data.Close() }()
	info, err := data.Stat()
	if err != nil {
		return false
	}
	var end int64
	var buf []byte
	for range words {
		record, ok := afterWord(idx, 8)
		if !ok || ctx.Err() != nil {
			return false
		}
		offset, n := int64(binary.BigEndian.Uint32(record)), int64(binary.BigEndian.Uint32(record[4:]))
		if n == 0 || offset+n > info.Size() {
			return false
		}
		end = max(end, offset+n)
		if int64(cap(buf)) < n {
			buf = make([]byte, n)
		}
		if _, err := data.ReadAt(buf[:n], offset); err != nil || !validArticle(buf[:n], fields["sametypesequence"]) {
			return false
		}
		idx = record[8:]
	}
	if len(idx) != 0 || end != info.Size() {
		return false
	}
	syn, err := os.ReadFile(base + ".syn")
	if err != nil {
		return os.IsNotExist(err) && aliases == 0
	}
	for range aliases {
		record, ok := afterWord(syn, 4)
		if !ok || uint64(binary.BigEndian.Uint32(record)) >= words {
			return false
		}
		syn = record[4:]
	}
	return len(syn) == 0
}

func afterWord(b []byte, width int) ([]byte, bool) {
	word, rest, ok := bytes.Cut(b, []byte{0})
	return rest, ok && len(word) > 0 && utf8.Valid(word) && len(rest) >= width
}

// Without a shared type sequence each field carries its type. With one,
// the last field consumes the remainder without a terminator or length.
func validArticle(b []byte, sequence string) bool {
	shared := sequence != ""
	for len(b) > 0 || len(sequence) > 0 {
		var kind byte
		if shared {
			if len(sequence) == 0 {
				return false
			}
			kind, sequence = sequence[0], sequence[1:]
		} else {
			kind, b = b[0], b[1:]
		}
		last := shared && len(sequence) == 0
		switch {
		case kind >= 'a' && kind <= 'z':
			var field []byte
			if last {
				return !bytes.Contains(b, []byte{0}) && utf8.Valid(b)
			}
			var ok bool
			field, b, ok = bytes.Cut(b, []byte{0})
			if !ok || !utf8.Valid(field) {
				return false
			}
		case kind >= 'A' && kind <= 'Z':
			if last {
				return true
			}
			if len(b) < 4 {
				return false
			}
			n := binary.BigEndian.Uint32(b)
			if uint64(n) > uint64(len(b)-4) {
				return false
			}
			b = b[4:][n:]
		default:
			return false
		}
	}
	return !shared
}
