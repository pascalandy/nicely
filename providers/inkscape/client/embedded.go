package client

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"  // An SVG can embed this format.
	_ "image/jpeg" // An SVG can embed this format.
	_ "image/png"  // An SVG can embed this format.
	"strings"
)

// checkEmbedded reads an image inside a drawing. Inkscape replaces a damaged one, and each one that is not base64, with a placeholder and exits 0.
func checkEmbedded(link string, depth int) error {
	head, data, found := strings.Cut(link, ",")
	kind, isBase64 := strings.CutSuffix(head, ";base64")
	if !found || !isBase64 {
		return refuse(Unsupported)
	}
	data = strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\r\n", r) {
			return -1
		}
		return r
	}, data)
	encoding := base64.RawStdEncoding
	if strings.HasSuffix(data, "=") {
		encoding = base64.StdEncoding
	}
	raw, err := encoding.DecodeString(data)
	if err != nil {
		return refuse(Broken)
	}
	kind, _, _ = strings.Cut(kind, ";")
	switch strings.ToLower(kind) {
	case "data:image/svg+xml":
		if depth > 3 {
			return refuse(Unsupported)
		}
		return checkNested(raw, depth+1)
	case "data:image/png", "data:image/jpeg", "data:image/jpg", "data:image/gif":
		if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
			return refuse(Broken)
		}
		return nil
	}
	return refuse(Unsupported)
}
