package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

const (
	containerName  = "META-INF/container.xml"
	encryptionName = "META-INF/encryption.xml"
)

type container struct {
	Roots []struct {
		Path string `xml:"full-path,attr"`
		Type string `xml:"media-type,attr"`
	} `xml:"rootfiles>rootfile"`
}

type packageFile struct {
	Items []struct {
		ID   string `xml:"id,attr"`
		Href string `xml:"href,attr"`
		Type string `xml:"media-type,attr"`
	} `xml:"manifest>item"`
	Spine struct {
		TOC string `xml:"toc,attr"`
	} `xml:"spine"`
}

type encryption struct {
	Data []struct {
		Method struct {
			Algorithm string `xml:"Algorithm,attr"`
		} `xml:"EncryptionMethod"`
	} `xml:"EncryptedData"`
}

// reader decodes an XML file in the encoding of its byte order mark, or else of its declaration.
func reader(data []byte) *xml.Decoder {
	marked := bytes.HasPrefix(data, []byte("\xFE\xFF")) || bytes.HasPrefix(data, []byte("\xFF\xFE")) || bytes.HasPrefix(data, []byte("\xEF\xBB\xBF"))
	d := xml.NewDecoder(transform.NewReader(bytes.NewReader(data), unicode.BOMOverride(transform.Nop)))
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(name string, r io.Reader) (io.Reader, error) {
		if marked {
			return r, nil
		}
		encoding, err := htmlindex.Get(name)
		if err != nil {
			return nil, err
		}
		return encoding.NewDecoder().Reader(r), nil
	}
	return d
}

// wellFormed reads an XML file to its end.
func wellFormed(data []byte) bool {
	d, elements := reader(data), 0
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return elements > 0
		}
		if err != nil {
			return false
		}
		if _, start := token.(xml.StartElement); start {
			elements++
		}
	}
}

func (b *book) readXML(name string, into any) error {
	data, err := b.text(name)
	if err != nil {
		return err
	}
	if !wellFormed(data) || reader(data).Decode(into) != nil {
		return damaged("package")
	}
	return nil
}

func (b *book) readPackage() error {
	var c container
	if err := b.readXML(containerName, &c); err != nil {
		return err
	}
	for _, root := range c.Roots {
		if root.Type == "application/oebps-package+xml" {
			b.opf = root.Path
			break
		}
	}
	var p packageFile
	if err := b.readXML(b.opf, &p); err != nil {
		return err
	}
	for _, item := range p.Items {
		name, found := b.find(item.Href)
		switch {
		case isChapter(item.Type, item.Href) && found:
			b.chapters[name] = true
		case isChapter(item.Type, item.Href):
			b.missing++
		case found && (item.ID == p.Spine.TOC && item.ID != "" || b.ncx == "" && item.Type == "application/x-dtbncx+xml"):
			b.ncx = name
		}
	}
	if len(b.chapters) == 0 {
		return damaged("package")
	}
	return nil
}

func isChapter(media, href string) bool {
	switch strings.ToLower(path.Ext(href)) {
	case ".htm", ".html", ".xhtml":
		return true
	}
	return media == "application/xhtml+xml" || media == "text/html"
}

// onlyFonts accepts the two methods that hide a font. Any other method encrypts the book.
func onlyFonts(data []byte) error {
	var e encryption
	if !wellFormed(data) || reader(data).Decode(&e) != nil {
		return damaged("package")
	}
	for _, d := range e.Data {
		if d.Method.Algorithm != "http://www.idpf.org/2008/embedding" && d.Method.Algorithm != "http://ns.adobe.com/pdf/enc#RC" {
			return &EncryptedError{}
		}
	}
	return nil
}
