package client

import (
	"os"
	"strconv"
	"strings"
)

// localInput returns the path to compare without changing the operand passed
// to mpv. A bare file:name is a literal filename. Only file:// is decoded.
func localInput(input string) string {
	if !IsURL(input) {
		return input
	}
	scheme, raw, _ := strings.Cut(input, "://")
	if !strings.EqualFold(scheme, "file") {
		return ""
	}

	// mpv keeps a malformed escape whole, so a%%41 stays as written. When that file is
	// absent, it also opens the name read one byte at a time, a%A. Protect the one it opens.
	name := decodeFileURL(raw, 3)
	if other := decodeFileURL(raw, 1); other != name {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			name = other
		}
	}
	// On Unix mpv can open localhost/... relative to the working directory.
	// If that name does not exist, also protect the conventional local path.
	if host, _, ok := strings.Cut(name, "/"); ok && strings.EqualFold(host, "localhost") {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			return name[len(host):]
		}
	}
	return name
}

// decodeFileURL decodes valid percent escapes, copies that many bytes of a malformed one, and
// treats +, ? and # as filename bytes. The file APIs of mpv stop at a decoded NUL.
func decodeFileURL(raw string, malformed int) string {
	var path strings.Builder
	for len(raw) > 0 {
		size := 1
		if raw[0] == '%' && len(raw) >= 3 {
			if n, err := strconv.ParseUint(raw[1:3], 16, 8); err == nil {
				if n == 0 {
					break
				}
				path.WriteByte(byte(n))
				raw = raw[3:]
				continue
			}
			size = malformed
		}
		path.WriteString(raw[:size])
		raw = raw[size:]
	}
	return path.String()
}
