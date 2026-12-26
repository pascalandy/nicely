package client

import (
	"archive/zip"
	"bytes"
	"path"
	"regexp"
	"strings"
)

// Facts says what a converted book holds.
type Facts struct {
	Documents, Spans, Marks, Replacements, Missing, CSSDocuments int
	HyphenationOn, HyphenationOff, TitlePage, Reprocessed        bool
}

const titlePage = "kepubify-titlepage-dummy.xhtml"

var (
	// spanTag is a Kobo span. A raw < never stands in the text of an XHTML file.
	spanTag = regexp.MustCompile(`<span\b[^<>]*\sid="kobo\.[0-9]+\.[0-9]+"`)
	comment = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// compare checks that a KEPUB holds each file of its source, and in each chapter the marks of Kobo and of the options.
func compare(before, after *book, o options) (Facts, error) {
	facts := Facts{Missing: before.missing}
	if err := after.readAll(); err != nil || !startsRight(after) {
		return facts, errDrift
	}
	if after.opf != before.opf || after.missing != before.missing {
		return facts, errDrift
	}
	for name, was := range before.files {
		now, found := after.files[name]
		switch {
		case name == mimeName:
		case dropped(name):
			if found {
				return facts, errDrift
			}
		case !found:
			return facts, errDrift
		case name == before.opf, name == before.ncx, before.chapters[name]:
		case now.CRC32 != was.CRC32 || now.UncompressedSize64 != was.UncompressedSize64:
			return facts, errDrift
		}
	}
	blank := path.Join(path.Dir(before.opf), titlePage)
	for name := range after.files {
		if _, known := before.files[name]; known || name == mimeName {
			continue
		}
		if name != blank {
			return facts, errDrift
		}
		facts.TitlePage = true
	}
	for name := range before.chapters {
		if dropped(name) {
			continue
		}
		old, err := before.text(name)
		if err != nil {
			return facts, err
		}
		if !after.chapters[name] {
			return facts, errDrift
		}
		text, err := after.text(name)
		if err != nil {
			return facts, errDrift
		}
		if !bytes.Contains(text, []byte(styleStart+`kobostylehacks">`)) {
			return facts, errDrift
		}
		for _, element := range o.styles {
			if !bytes.Contains(text, []byte(element)) {
				return facts, errDrift
			}
		}
		facts.Reprocessed = facts.Reprocessed || spanTag.Match(comment.ReplaceAll(old, nil))
		facts.add(text)
	}
	return facts, nil
}

// startsRight checks the first file, by which a reader knows an EPUB book.
func startsRight(b *book) bool {
	first := b.zip.File[0]
	if first.Name != mimeName || first.Method != zip.Store {
		return false
	}
	text, err := b.text(mimeName)
	return err == nil && string(text) == mimeText
}

// add counts what one chapter holds.
func (f *Facts) add(text []byte) {
	f.Documents++
	holds := func(class string) bool { return bytes.Contains(text, []byte(styleStart+class+`">`)) }
	f.HyphenationOn = f.HyphenationOn || holds(classOn)
	f.HyphenationOff = f.HyphenationOff || holds(classOff)
	if holds(classCSS) {
		f.CSSDocuments++
	}
	text = comment.ReplaceAll(text, nil)
	f.Spans += len(spanTag.FindAll(text, -1))
	body := text[max(0, bytes.Index(text, []byte("<body"))):]
	for _, r := range string(body) {
		if strings.ContainsRune("“”‘’–—…", r) {
			f.Marks++
		}
	}
}

// replaced checks that a book differs from the plain one by the replacements alone, and counts them.
func (f *Facts) replaced(plain, changed *book, o options) error {
	if changed.readAll() != nil || len(plain.files) != len(changed.files) {
		return errDrift
	}
	*f = Facts{Missing: f.Missing, TitlePage: f.TitlePage, Reprocessed: f.Reprocessed}
	added := path.Join(path.Dir(plain.opf), titlePage)
	for name, was := range plain.files {
		now, found := changed.files[name]
		if !found {
			return errDrift
		}
		if !plain.chapters[name] || f.TitlePage && name == added {
			if now.CRC32 != was.CRC32 || now.UncompressedSize64 != was.UncompressedSize64 {
				return errDrift
			}
			continue
		}
		old, err := plain.text(name)
		if err != nil {
			return errDrift
		}
		want := old
		for _, r := range o.replace {
			f.Replacements += bytes.Count(want, []byte(r.find))
			want = bytes.ReplaceAll(want, []byte(r.find), []byte(r.with))
		}
		text, err := changed.text(name)
		if err != nil || !bytes.Equal(text, want) {
			return errDrift
		}
		if wellFormed(old) && !wellFormed(text) {
			return invalid("markup", "the replacements break the markup of the book")
		}
		f.add(text)
	}
	return nil
}
