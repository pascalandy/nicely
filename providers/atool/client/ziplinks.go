package client

import (
	"archive/zip"
	"io"
	"unicode/utf8"
)

const (
	unixKind = 0o170000
	unixLink = 0o120000
)

// linkSystems are the systems of the maker for which unzip makes a link. For any other, it writes a file.
var linkSystems = map[uint16]bool{2: true, 3: true, 5: true, 16: true, 30: true}

// zipLinks marks the links of a zip. The listing of unzip shows a link as a file, and atool cannot ask unzip for more.
// Both follow the order of the central directory, so an entry has the same place in each.
func zipLinks(path string, entries []Entry) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return fail(CodeInvalidArchive, "invalid_archive", path)
	}
	defer func() { _ = r.Close() }()
	if len(r.File) != len(entries) {
		return errShape(path, "the listing names %d members, and the directory of the file %d", len(entries), len(r.File))
	}
	for i, f := range r.File {
		if linkSystems[f.CreatorVersion>>8] && f.ExternalAttrs>>16&unixKind == unixLink {
			entries[i].Kind, entries[i].Size, entries[i].Target = KindLink, 0, linkTarget(f)
		}
	}
	return nil
}

// linkTarget reads what a link names. An encrypted or damaged one stays empty.
func linkTarget(f *zip.File) string {
	if f.Flags&1 != 0 {
		return ""
	}
	r, err := f.Open()
	if err != nil {
		return ""
	}
	defer func() { _ = r.Close() }()
	text, err := io.ReadAll(io.LimitReader(r, 4096))
	if err != nil || !utf8.Valid(text) {
		return ""
	}
	return string(text)
}
