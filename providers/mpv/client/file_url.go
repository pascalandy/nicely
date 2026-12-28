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

	// mpv decodes valid percent escapes, leaves malformed ones and treats +,
	// ? and # as filename bytes. Its file APIs stop at a decoded NUL.
	var path strings.Builder
	for len(raw) > 0 {
		if raw[0] == '%' && len(raw) >= 3 {
			if n, err := strconv.ParseUint(raw[1:3], 16, 8); err == nil {
				if n == 0 {
					break
				}
				path.WriteByte(byte(n))
				raw = raw[3:]
				continue
			}
		}
		path.WriteByte(raw[0])
		raw = raw[1:]
	}
	name := path.String()
	// On Unix mpv can open localhost/... relative to the working directory.
	// If that name does not exist, also protect the conventional local path.
	if host, _, ok := strings.Cut(name, "/"); ok && strings.EqualFold(host, "localhost") {
		if _, err := os.Stat(name); os.IsNotExist(err) {
			return name[len(host):]
		}
	}
	return name
}
