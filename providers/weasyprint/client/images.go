package client

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	comment = regexp.MustCompile(`(?s)<!--.*?-->|/\*.*?\*/`)
	// linked finds the images and stylesheets that a page or a stylesheet names.
	linked = regexp.MustCompile(`(?i)(?:\b(src|data|href)\s*=\s*|\burl\(\s*)(?:"([^"]*)"|'([^']*)'|([^\s"'>)]+))|@import\s*(?:"([^"]*)"|'([^']*)')`)
)

// damagedImages counts the local images that stop before their end, or that hold a wrong checksum.
// weasyprint prints them with gray or shifted parts, and its log says nothing. See sources/weasyprint-cut-images.txt.
func damagedImages(page string, stylesheets []string) int {
	files, count := append([]string{local(page)}, stylesheets...), 0
	for i := 0; i < len(files); i++ {
		raw, err := os.ReadFile(files[i])
		if err != nil {
			continue
		}
		if i > len(stylesheets) && !strings.EqualFold(filepath.Ext(files[i]), ".css") {
			if damaged(raw) {
				count++
			}
			continue
		}
		for _, match := range linked.FindAllStringSubmatch(comment.ReplaceAllString(string(raw), ""), -1) {
			target, err := url.Parse(strings.TrimSpace(html.UnescapeString(strings.Join(match[2:], ""))))
			if err != nil || target.Path == "" || target.Host != "" || target.Scheme != "" && target.Scheme != "file" {
				continue
			}
			path := target.Path
			if !filepath.IsAbs(path) {
				path = filepath.Join(filepath.Dir(files[i]), path)
			}
			// A plain link to an image does not print it.
			if strings.EqualFold(match[1], "href") && !strings.EqualFold(filepath.Ext(path), ".css") || slices.Contains(files, path) {
				continue
			}
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				files = append(files, path)
			}
		}
	}
	return count
}

// damaged reads the frame of a PNG, JPEG, or GIF image up to its end mark. Every other format passes.
func damaged(raw []byte) bool {
	switch {
	case bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")):
		return !endsPNG(raw[8:])
	case bytes.HasPrefix(raw, []byte("\xff\xd8\xff")):
		return !endsJPEG(raw[2:])
	case bytes.HasPrefix(raw, []byte("GIF8")):
		return !bytes.HasSuffix(bytes.TrimRight(raw, "\x00\r\n"), []byte(";"))
	}
	return false
}

// endsPNG walks over the chunks: a length, a name, the data, and a checksum.
func endsPNG(raw []byte) bool {
	for len(raw) >= 12 {
		size := uint64(binary.BigEndian.Uint32(raw))
		if size > uint64(len(raw)-12) {
			return false
		}
		if binary.BigEndian.Uint32(raw[8+size:]) != crc32.ChecksumIEEE(raw[4:8+size]) {
			return false
		}
		if string(raw[4:8]) == "IEND" {
			return true
		}
		raw = raw[12+size:]
	}
	return false
}

// endsJPEG skips the segments before the picture, because a preview in them has its own end mark.
func endsJPEG(raw []byte) bool {
	for len(raw) >= 4 && raw[0] == 0xff {
		if raw[1] == 0xff {
			raw = raw[1:]
			continue
		}
		if raw[1] == 0xda {
			return bytes.Contains(raw, []byte("\xff\xd9"))
		}
		size := 2 + int(binary.BigEndian.Uint16(raw[2:]))
		if size > len(raw) {
			return false
		}
		raw = raw[size:]
	}
	return false
}
