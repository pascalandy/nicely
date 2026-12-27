package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func box(name, body string) string {
	return string(big.AppendUint32(nil, uint32(len(body)+8))) + name + body
}

func sample(tags string) string {
	return box("ftyp", "M4A \x00\x00\x00\x00") + box("moov", box("mvhd", string(make([]byte, 100)))+box("udta", box("meta", "\x00\x00\x00\x00"+box("ilst", tags)))) + box("mdat", "music")
}

func parse(t *testing.T, b string) movie {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.mp4")
	if err := os.WriteFile(path, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := readMovie(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSizes(t *testing.T) {
	s := sample("") + "\x00\x00\x00\x01mdat" + string(big.AppendUint64(nil, 19)) + "two" + "\x00\x00\x00\x00mdatlast"
	m := parse(t, s)
	if len(m.media) != 3 || m.media[0] == m.media[1] {
		t.Fatal(m.media)
	}
	for _, bad := range []string{s[:len(s)-6], sample(box("\xa9nam", box("data", "short"))), sample("") + "\x00\x00\x00\x01mdat" + string(bytes.Repeat([]byte{255}, 8))} {
		var got movie
		if err := got.walk(bytes.NewReader([]byte(bad)), 0, int64(len(bad)), "", 0); err == nil {
			t.Fatal("accepted damaged box")
		}
	}
}

func TestExactTags(t *testing.T) {
	tag := func(name, text string) string { return box(name, box("data", "\x00\x00\x00\x01\x00\x00\x00\x00"+text)) }
	other := tag("\xa9ART", "Hello")
	title := tag("\xa9nam", "Hello")
	m := parse(t, sample(other))
	c := provider.Call{Flags: map[string]string{"title": "Hello"}}
	p, err := prepare(c, "set", m)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.verify(c, "set", m, parse(t, sample(other+title))); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{other, title, title + title + other, other + tag("\xa9nam", "Hello world"), other + box("\xa9nam", box("data", "\x00\x00\x00\x15\x00\x00\x00\x00Hello"))} {
		if p.verify(c, "set", m, parse(t, sample(bad))) == nil {
			t.Fatal("accepted incorrect tag")
		}
	}
	if p.verify(c, "set", m, parse(t, sample(other+title)+"\x00\x00\x00\x08mdat")) == nil {
		t.Fatal("accepted added media")
	}
}

func TestInvalidValues(t *testing.T) {
	for k, v := range map[string]string{"stik": "Bogus", "track-number": "abc", "disk": "1/65536", "tagtime": "yesterday", "bpm": "65536", "content-rating": "Invalid", "sort-order": "other=test", "advisory": "unknown"} {
		if _, err := prepare(provider.Call{Flags: map[string]string{k: v}}, "set", movie{tags: map[string][]string{}}); !errors.Is(err, ErrInvalid) {
			t.Fatal(k, err)
		}
	}
	if !errors.Is(failure("AtomicParsley error: filename/filepath was too long."), ErrInvalid) || !errors.Is(failure("unknown"), errUnverified) {
		t.Fatal("exit mapping")
	}
}
