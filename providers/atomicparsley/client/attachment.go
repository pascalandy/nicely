package client

import (
	"os"
	"strings"
)

// AtomicParsley 20240608 overwrites the UUID description with the file size.
// Rebuild the header its own reader expects, keeping the attachment in place.
func attachmentHeader(description, ext, mime string, size int) string {
	if description == "" {
		description = "[none]"
	}
	if mime == "" {
		mime = "none"
	}
	b := big.AppendUint32(nil, 88)
	b = big.AppendUint32(b, 0)
	b = big.AppendUint32(b, uint32(len(description)+1))
	b = append(b, description...)
	b = append(b, 0)
	for _, field := range []string{ext, mime} {
		b = append(b, byte(len(field)+1))
		b = append(b, field...)
		b = append(b, 0)
	}
	return string(big.AppendUint32(b, uint32(size)))
}

func attachmentFields(v string) (map[string]any, string) {
	if len(v) < 12 || big.Uint32([]byte(v[:4])) != 88 || v[4:8] != "\x00\x00\x00\x00" {
		return nil, ""
	}
	fields := map[string]any{}
	v = v[8:]
	for _, key := range []string{"description", "extension", "mime"} {
		if len(v) < 4 {
			return nil, ""
		}
		n := int(v[0])
		if key == "description" {
			n = int(big.Uint32([]byte(v[:4])))
			v = v[4:]
		} else {
			v = v[1:]
		}
		if n < 1 || n > len(v) || v[n-1] != 0 {
			return nil, ""
		}
		fields[key] = v[:n-1]
		v = v[n:]
	}
	if len(v) < 4 || int(big.Uint32([]byte(v[:4]))) != len(v)-4 {
		return nil, ""
	}
	fields["bytes"] = len(v) - 4
	return fields, v[4:]
}

func (p *edit) restoreAttachment(path, key string, m movie) error {
	pos, ok := m.positions[key]
	got := m.tags[key]
	want := p.want[key][0]
	if !ok || len(got) != 1 || len(got[0]) != len(want) {
		return errUnverified
	}
	_, data := attachmentFields(want)
	if data == "" || !strings.HasSuffix(got[0], data) {
		return errUnverified
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.WriteAt([]byte(want[:len(want)-len(data)]), pos)
	return err
}
