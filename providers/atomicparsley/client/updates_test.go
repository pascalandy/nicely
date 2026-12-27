package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestReverseDNSValues(t *testing.T) {
	const prefix = "\x00\x00\x00\x01\x00\x00\x00\x00"
	tag := func(domain string, values ...string) string {
		b := box("mean", "\x00\x00\x00\x00"+domain) + box("name", "\x00\x00\x00\x00FOO")
		for _, v := range values {
			b += box("data", prefix+v)
		}
		return box("----", b)
	}
	m := parse(t, sample(tag("org.a", "one", "two")+tag("org.b", "other")))
	key := ilst + "----:org.a:FOO"

	if !slices.Equal(m.tags[key], []string{prefix + "one", prefix + "two"}) || len(m.tags) != 2 {
		t.Fatal(m.tags)
	}
	c := provider.Call{Lists: map[string][]string{"tag": {"FOO=three", "FOO=four"}}, Flags: map[string]string{"domain": "org.a"}}
	p, e := prepare(c, "set", m)
	if e != nil {
		t.Fatal(e)
	}
	if p.verify(c, "set", m, parse(t, sample(tag("org.b", "other")+tag("org.a", "three", "four")))) != nil {
		t.Fatal(p.want)
	}
	c.Lists["tag"] = []string{"tag=FOO"}
	c.Flags["domain"] = "org.b"
	p, e = prepare(c, "delete", m)
	if e != nil || !slices.Equal(p.args, []string{"--rDNSatom", "", "name=FOO", "domain=org.b"}) || len(p.want[key]) != 2 {
		t.Fatal(p, e)
	}
}

func TestTranslations(t *testing.T) {
	for _, key := range []string{"moov.udta.titl", "moov.udta.cprt"} {
		en := "\x00\x00\x00\x00\x15\xc7Hello\x00"
		fr := "\x00\x00\x00\x00\x1a\x41Bonjour\x00"
		m := movie{tags: map[string][]string{key: {en, fr}}}
		if !sameTags(m.tags, map[string][]string{key: {fr, en}}) || sameTags(m.tags, map[string][]string{key: {fr, fr}}) {
			t.Fatal(key)
		}
		p, e := prepare(provider.Call{Args: []string{"in", "out", key + ":lang=eng"}}, "remove", m)
		if e != nil || !slices.Equal(p.want[key], []string{fr}) {
			t.Fatal(p, e)
		}
		p, e = prepare(provider.Call{Args: []string{"in", "out", key}}, "remove", m)
		if e != nil || len(p.want) != 0 || len(p.args) != 4 {
			t.Fatal(p, e)
		}
	}
}

func TestFrameTypes(t *testing.T) {
	dir := t.TempDir()
	png := filepath.Join(dir, "cover.png")
	text := filepath.Join(dir, "note.txt")
	for path, v := range map[string]string{png: "\x89PNG\r\n\x1a\nIEND\xaeB\x60\x82", text: "Note"} {
		if err := os.WriteFile(path, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := provider.Call{Args: []string{"in", filepath.Join(dir, "out")}, Lists: map[string][]string{"frame": {"APIC=" + png, "GEOB=" + text}}}
	p, e := prepare(c, "set-id3", movie{tags: map[string][]string{}})
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Contains(p.args, "mimetype=image/png") || !slices.Contains(p.args, "mimetype=application/octet-stream") {
		t.Fatal(p.args)
	}
	for k, v := range p.want {
		if strings.HasSuffix(k, ":GEOB") && !strings.Contains(v[0], "application/octet-stream") {
			t.Fatal(k)
		}
	}
}

func TestReplaceBinaryFrame(t *testing.T) {
	const prefix = "moov.meta.ID32:15c7:"
	old := movie{tags: map[string][]string{
		prefix + "UFID": {"\x00\x00owner\x00identifier"},
		prefix + "POPM": {"\x00\x00a@b.c\x00\x01\x00\x00\x00\x09"},
	}}
	for _, id := range []string{"UFID", "POPM"} {
		c := provider.Call{Lists: map[string][]string{"frame": {id + "=new"}}, Flags: map[string]string{"owner-id": "new-id", "rating": "200", "counter": "10"}}
		p, err := prepare(c, "set-id3", old)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.mask) != 2 || len(p.replacements) != 2 || !slices.Contains(p.args, p.mask[prefix+id]) {
			t.Fatal(p)
		}
		for _, r := range p.replacements {
			if !slices.Equal(p.want[prefix+r.frame], []string{"\x00\x00" + r.body}) {
				t.Fatal(r)
			}
		}
	}
}

func TestAppleDomain(t *testing.T) {
	const occupied = "org.ncly.0000000"
	p := edit{want: map[string][]string{ilst + "----:" + occupied + ":FOO": {"old"}}}
	d := p.tagDomain(appleDomain, []string{"FOO=one", "FOO=two"})
	if d == occupied || d == appleDomain || len(d) != len(appleDomain) {
		t.Fatal(d)
	}
	path := filepath.Join(t.TempDir(), "stage")
	contents := sample(box("----", box("mean", "\x00\x00\x00\x00"+d)+box("name", "\x00\x00\x00\x00FOO")+box("data", "\x00\x00\x00\x01\x00\x00\x00\x00one")))
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.restoreDomain(path, parse(t, contents)); err != nil {
		t.Fatal(err)
	}
	m, err := readMovie(path)
	if err != nil || len(m.tags[ilst+"----:"+appleDomain+":FOO"]) != 1 {
		t.Fatal(m.tags, err)
	}
}

func TestAttachmentFields(t *testing.T) {
	v := attachmentHeader("Note", ".txt", "text/plain", 5) + "hello"
	fields, data := attachmentFields(v)
	if fields["description"] != "Note" || fields["extension"] != ".txt" || fields["mime"] != "text/plain" || data != "hello" {
		t.Fatal(fields, data)
	}
	for i := 0; i < len(v); i++ {
		if f, _ := attachmentFields(v[:i]); f != nil {
			t.Fatal(i)
		}
	}
	if string(attachment(v)) != "hello" {
		t.Fatal(v)
	}
}
