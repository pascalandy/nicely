package client

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"  // An SVG can embed this format.
	_ "image/jpeg" // An SVG can embed this format.
	_ "image/png"  // An SVG can embed this format.
	"net/url"
	"strings"
)

// checkEmbedded reads an image inside a drawing: Inkscape replaces a damaged one with a placeholder and exits 0.
func checkEmbedded(link string, depth int) error {
	head, data, found := strings.Cut(link[len("data:"):], ",")
	if !found {
		return refuse(Broken)
	}
	var raw []byte
	if kind, isBase64 := strings.CutSuffix(strings.TrimSpace(head), "base64"); isBase64 {
		head = kind
		data = strings.Map(func(r rune) rune {
			if strings.ContainsRune(" \t\r\n=", r) {
				return -1
			}
			return r
		}, data)
		b, err := base64.RawStdEncoding.DecodeString(data)
		if err != nil {
			return refuse(Broken)
		}
		raw = b
	} else {
		text, err := url.PathUnescape(data)
		if err != nil {
			return refuse(Broken)
		}
		raw = []byte(text)
	}
	kind, _, _ := strings.Cut(strings.ToLower(head), ";")
	switch strings.TrimSpace(kind) {
	case "image/svg+xml":
		if depth > 3 {
			return refuse(Unsupported)
		}
		return checkNested(raw, depth+1)
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "":
		if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
			return refuse(Broken)
		}
		return nil
	}
	return refuse(Unsupported)
}
