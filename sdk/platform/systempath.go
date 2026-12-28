package platform

import (
	"runtime"
	"strings"
)

// SystemPath expands only the system aliases of macOS before a caller
// checks for links. Keep user-controlled links visible to that check.
func SystemPath(abs string) string {
	if runtime.GOOS == "darwin" {
		switch {
		case abs == "/var", strings.HasPrefix(abs, "/var/"), abs == "/tmp", strings.HasPrefix(abs, "/tmp/"):
			return "/private" + abs
		}
	}
	return abs
}
