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

// resolveBaseDir returns the physical path of an existing local directory.
func resolveBaseDir(raw string) (string, error) {
	if raw == "" || !utf8.ValidString(raw) || strings.Contains(raw, "://") {
		return "", invalid("base", "expected a local directory")
	}
	info, err := os.Stat(raw)
	if err != nil || !info.IsDir() {
		return "", invalid("base", "expected an existing directory")
	}
	if !filepath.IsAbs(raw) {
		wd, err := os.Getwd()
		if err != nil {
			return "", invalid("base", "expected a local directory")
		}
		// Resolve the working directory and the operand together. Join would
		// collapse ".." before following a symlink in either path.
		raw = wd + string(filepath.Separator) + raw
	}
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil || !utf8.ValidString(resolved) {
		return "", invalid("base", "expected a local directory")
	}
	return resolved, nil
}

// local keeps monolith from reading a relative path as an option or as a URL.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}
