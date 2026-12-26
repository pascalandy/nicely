package client

import (
	"archive/zip"
	"bytes"
	"io"
	"net/url"
	"os"
	"path"
	"strings"
)

const (
	// bookLimit bounds a book, packed and unpacked. textLimit bounds each file that the client holds in memory.
	// index refuses a larger size of the ZIP index, and unpack never reads past that size.
	bookLimit = 2 << 30
	textLimit = 64 << 20
	mimeName  = "mimetype"
	mimeText  = "application/epub+zip"
)

// book is an open EPUB file. chapters holds the names of the XHTML files that its package names.
type book struct {
	zip      *zip.ReadCloser
	files    map[string]*zip.File
	opf, ncx string
	chapters map[string]bool
	missing  int
}

func (b *book) close() { _ = b.zip.Close() }

// copyBook makes a private copy of a book.
func copyBook(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	info, err := in.Stat()
	if err == nil && info.Size() > bookLimit {
		err = &BookError{from, "large"}
	}
	var size int64
	if err == nil {
		size, err = io.Copy(out, io.LimitReader(in, bookLimit+1))
	}
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err == nil && size > bookLimit {
		return &BookError{from, "large"}
	}
	return err
}

func openBook(name string) (*book, error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return nil, damaged("zip")
	}
	b := &book{zip: z, files: map[string]*zip.File{}, chapters: map[string]bool{}}
	if err := b.index(); err != nil {
		b.close()
		return nil, err
	}
	return b, nil
}

func (b *book) index() error {
	var total uint64
	for _, f := range b.zip.File {
		if _, twice := b.files[f.Name]; twice || f.Name == "" {
			return damaged("zip")
		}
		b.files[f.Name] = f
		if total += f.UncompressedSize64; f.UncompressedSize64 > bookLimit || total > bookLimit {
			return damaged("large")
		}
	}
	return b.readPackage()
}

// unpack decodes one file, and checks its length and its checksum. The size in the ZIP index can be a lie,
// so it reads at most one byte more.
func unpack(f *zip.File, to io.Writer) error {
	r, err := f.Open()
	if err != nil {
		return damaged("zip")
	}
	defer func() { _ = r.Close() }()
	size := int64(f.UncompressedSize64) //nolint:gosec // index refused a size over bookLimit.
	if n, err := io.Copy(to, io.LimitReader(r, size+1)); err != nil || n != size {
		return damaged("zip")
	}
	return nil
}

// text returns a file of the book.
func (b *book) text(name string) ([]byte, error) {
	f, found := b.files[name]
	if !found {
		return nil, damaged("package")
	}
	if f.UncompressedSize64 > textLimit {
		return nil, damaged("large")
	}
	var data bytes.Buffer
	if err := unpack(f, &data); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

// readAll decodes each file, because kepubify copies most of them without a look at their checksum.
func (b *book) readAll() error {
	for _, f := range b.zip.File {
		if err := unpack(f, io.Discard); err != nil {
			return err
		}
	}
	return nil
}

// refuse reports what kepubify converts with exit 0 although the result is of no use.
func (b *book) refuse() error {
	for name := range b.chapters {
		if b.files[name].UncompressedSize64 > textLimit {
			return damaged("large")
		}
	}
	if err := b.readAll(); err != nil {
		return err
	}
	if _, found := b.files[encryptionName]; !found {
		return nil
	}
	data, err := b.text(encryptionName)
	if err != nil {
		return err
	}
	return onlyFonts(data)
}

// find returns the name in the ZIP file of an address in the package, as epubHref and Convert of kepubify do.
func (b *book) find(href string) (string, bool) {
	plain := path.Join(path.Dir(b.opf), href)
	names := []string{plain}
	if decoded, err := url.PathUnescape(href); err == nil && decoded != href {
		names = []string{path.Join(path.Dir(b.opf), decoded), plain}
	}
	for _, name := range names {
		if _, found := b.files[name]; found {
			return name, true
		}
	}
	for _, f := range b.zip.File {
		if strings.EqualFold(f.Name, names[0]) {
			return f.Name, true
		}
	}
	return "", false
}

// dropped names the files that transformFileFilter of kepubify leaves out, and the folders.
func dropped(name string) bool {
	switch path.Base(name) {
	case "calibre_bookmarks.txt", "iTunesMetadata.plist", "iTunesArtwork.plist", ".DS_Store", ".DS_STORE", "thumbs.db", "Thumbs.db":
		return true
	}
	return strings.HasPrefix(name, "__MACOSX/") || strings.HasSuffix(name, "/")
}
