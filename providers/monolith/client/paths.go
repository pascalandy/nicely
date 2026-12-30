package client

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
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

// resolveBaseDir validates a local base directory before resolving symlinks and making it absolute.
func resolveBaseDir(raw string) (string, error) {
	if raw == "" || !utf8.ValidString(raw) || strings.Contains(raw, "://") {
		return "", invalid("base", "expected a local directory")
	}
	info, err := os.Stat(raw)
	if err != nil || !info.IsDir() {
		return "", invalid("base", "expected an existing directory")
	}
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return "", invalid("base", "expected an existing directory")
	}
	abs, err := filepath.Abs(resolved)
	if err != nil || !utf8.ValidString(abs) {
		return "", invalid("base", "expected a local directory")
	}
	return abs, nil
}

// local keeps monolith from reading a relative path as an option or as a URL.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}
