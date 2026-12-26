package client

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// These limits are the ones of markitdown 0.1.10 for a ZIP. See sources/markitdown-experiments.txt.
const (
	memberLimit = 32 << 20
	totalLimit  = 128 << 20
	entryLimit  = 10_000
	depthLimit  = 16
)

var (
	errLimit  = errors.New("archive over a limit")
	errLocked = errors.New("archive with encrypted entries")
)

// mediaSuffixes name the images, sounds, and videos that this provider refuses.
var mediaSuffixes = []string{
	".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".avif",
	".wav", ".mp3", ".m4a", ".mp4", ".flac", ".ogg", ".aac", ".mov", ".mkv", ".webm", ".avi",
}

func memberName(f *zip.File) string {
	if !f.NonUTF8 {
		return f.Name
	}
	// markitdown reads such a name in the first code page of DOS.
	name, err := charmap.CodePage437.NewDecoder().String(f.Name)
	if err != nil {
		return f.Name
	}
	return name
}

func readMember(f *zip.File, limit int64) ([]byte, error) {
	if f.Flags&1 != 0 {
		return nil, errLocked
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errLimit
	}
	return data, err
}

func findMember(z *zip.Reader, name string) *zip.File {
	at := slices.IndexFunc(z.File, func(f *zip.File) bool { return f.Name == name })
	if at < 0 {
		return nil
	}
	return z.File[at]
}

// zipKind tells what a ZIP holds: an Office document, an e-book, or only files.
func zipKind(z *zip.Reader) Format {
	if f := findMember(z, "[Content_Types].xml"); f != nil {
		types, err := readMember(f, memberLimit)
		if err != nil {
			return FormatZIP
		}
		for mark, format := range map[string]Format{
			"wordprocessingml.document.main+xml":   FormatDOCX,
			"presentationml.presentation.main+xml": FormatPPTX,
			"spreadsheetml.sheet.main+xml":         FormatXLSX,
		} {
			if bytes.Contains(types, []byte(mark)) {
				return format
			}
		}
	}
	if findMember(z, "META-INF/container.xml") != nil {
		return FormatEPUB
	}
	return FormatZIP
}

// scan reads the entries of a ZIP that markitdown converts one by one.
type scan struct {
	total   int64
	entries int
	// names holds every file, also of an inner ZIP, because each one gets a heading when it is converted.
	names []string
}

// files checks every entry of the ZIP. It returns the name of an image, a sound, or a video.
func (s *scan) files(z *zip.Reader, depth int, listed bool) (string, error) {
	s.entries += len(z.File)
	if s.entries > entryLimit || depth > depthLimit {
		return "", errLimit
	}
	for _, f := range z.File {
		name := memberName(f)
		if strings.HasSuffix(name, "/") {
			continue
		}
		if listed {
			s.names = append(s.names, name)
		}
		if slices.Contains(mediaSuffixes, strings.ToLower(path.Ext(name))) {
			return name, nil
		}
		data, err := readMember(f, min(memberLimit, totalLimit-s.total))
		if errors.Is(err, zip.ErrAlgorithm) {
			// markitdown skips an entry with another compression, and the missing heading tells it.
			continue
		}
		if err != nil {
			return "", err
		}
		s.total += int64(len(data))
		if isMedia(data) {
			return name, nil
		}
		if media, err := s.inner(name, data, depth, listed); media != "" || err != nil {
			return media, err
		}
	}
	return "", nil
}

func (s *scan) inner(name string, data []byte, depth int, listed bool) (string, error) {
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "", nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || zipKind(z) != FormatZIP {
		return "", nil //nolint:nilerr // markitdown skips a broken inner file, and the missing heading tells it.
	}
	return s.files(z, depth+1, listed && strings.EqualFold(path.Ext(name), ".zip"))
}

// checkPackage reads every part of an Office document or an e-book, so a damaged one stops before the conversion.
func checkPackage(z *zip.Reader, format Format) error {
	left := int64(4 * totalLimit)
	for _, f := range z.File {
		if f.Flags&1 != 0 {
			return errLocked
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		n, err := io.Copy(io.Discard, io.LimitReader(r, left+1))
		_ = r.Close()
		if err != nil {
			return err
		}
		if left -= n; left < 0 {
			return errLimit
		}
	}
	if format == FormatEPUB {
		return checkBook(z)
	}
	return nil
}

var errBook = errors.New("e-book without one of its chapters")

func decodeMember(z *zip.Reader, name string, into any) error {
	f := findMember(z, name)
	if f == nil {
		return errBook
	}
	data, err := readMember(f, memberLimit)
	if err != nil {
		return err
	}
	return xml.Unmarshal(data, into)
}

// checkBook finds each chapter of the reading order. markitdown leaves out a missing one in silence.
func checkBook(z *zip.Reader) error {
	if f := findMember(z, "META-INF/encryption.xml"); f != nil {
		data, err := readMember(f, memberLimit)
		if err != nil {
			return err
		}
		var locked struct {
			Items []struct {
				URI string `xml:"URI,attr"`
			} `xml:"EncryptedData>CipherData>CipherReference"`
		}
		if err := xml.Unmarshal(data, &locked); err != nil {
			return err
		}
		for _, item := range locked.Items {
			// Encrypted fonts are common and harmless. An encrypted chapter is not.
			if ext := strings.ToLower(path.Ext(item.URI)); ext == ".html" || ext == ".xhtml" || ext == ".htm" || ext == ".svg" {
				return errLocked
			}
		}
	}
	var container struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := decodeMember(z, "META-INF/container.xml", &container); err != nil {
		return err
	}
	if len(container.Roots) == 0 {
		return errBook
	}
	root := container.Roots[0].Path
	var book struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			ID string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := decodeMember(z, root, &book); err != nil {
		return err
	}
	files := map[string]string{}
	for _, item := range book.Items {
		files[item.ID] = item.Href
	}
	for _, ref := range book.Spine {
		href, listed := files[ref.ID]
		plain, err := url.PathUnescape(href)
		if err != nil {
			plain = href
		}
		chapter := findMember(z, path.Join(path.Dir(root), plain))
		if chapter == nil {
			chapter = findMember(z, path.Join(path.Dir(root), href))
		}
		if !listed || chapter == nil {
			return errBook
		}
		text, err := readMember(chapter, memberLimit)
		if err != nil {
			return err
		}
		// markitdown leaves out a cut chapter in silence. A chapter is a page or a drawing.
		if text = bytes.ToLower(text); !bytes.Contains(text, []byte("</html")) && !bytes.Contains(text, []byte("</svg")) {
			return errBook
		}
	}
	return nil
}
