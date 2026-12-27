package client

import (
	"net/url"
	"path/filepath"
	"strings"
)

// inputPath decodes a local file URL once, before any path or overwrite checks.
// A single slash in file:/name still names a relative path under the directory file:.
func inputPath(raw string) (string, error) {
	scheme, _, uri := strings.Cut(raw, "://")
	if !uri || strings.Contains(scheme, "/") {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(scheme, "file") || u.User != nil ||
		(u.Host != "" && !strings.EqualFold(u.Host, "localhost")) ||
		!filepath.IsAbs(u.Path) || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(raw, "?#") || strings.ContainsAny(u.Path, "\\\x00") {
		return "", invalid("url", "expected a local file URL without a remote authority, query or fragment")
	}
	return u.Path, nil
}
