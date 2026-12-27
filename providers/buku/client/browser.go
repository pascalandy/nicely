package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// browserEnv limits discovery to the profile staged for this import.
func browserEnv(home string) []string {
	return []string{"HOME=" + home, "LOCALAPPDATA=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_DATA_HOME=" + filepath.Join(home, "data"), "XDG_CACHE_HOME=" + filepath.Join(home, "cache"), "XDG_STATE_HOME=" + filepath.Join(home, "state"), "XDG_RUNTIME_DIR=" + home, "TMPDIR=" + home, "PATH=" + os.Getenv("PATH")}
}

// browser imports one Chromium snapshot into a private database. Only that
// database goes through the usual preview, write and read-back checks.
func (c Client) browser(ctx context.Context, dir, input string, before []Bookmark, count *int) (step, error) {
	data, err := os.ReadFile(input)
	if err != nil {
		return step{}, err
	}
	countURLs, valid := browserTree(data)
	if !valid {
		return step{}, &CodeError{Code: CodeInputInvalid, Detail: input}
	}
	if countURLs == 0 {
		return step{}, &CodeError{Code: CodeNoBookmarks, Detail: input}
	}
	home, err := filepath.Abs(dir)
	if err != nil {
		return step{}, err
	}
	base := ".config/chromium"
	switch runtime.GOOS {
	case "darwin":
		base = "Library/Application Support/Chromium"
	case "windows":
		base = "Chromium/User Data"
	}
	profile := filepath.Join(home, base, "Default")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return step{}, err
	}
	if err := os.WriteFile(filepath.Join(profile, "Bookmarks"), data, 0o600); err != nil {
		return step{}, err
	}
	c.browserHome = home
	db := filepath.Join(home, "browser.db")
	var decided *WrapError
	if _, _, err := c.run(ctx, db, input, duplicate, "--ai"); errors.As(err, &decided) {
		return step{}, err
	} else if err != nil {
		return step{}, &CodeError{Code: CodeInputInvalid, Detail: input}
	}
	found, err := c.list(ctx, db, input)
	if err != nil {
		return step{}, err
	}
	*count = len(found)
	if len(found) == 0 {
		return step{}, &CodeError{Code: CodeNoBookmarks, Detail: input}
	}
	return step{[]string{"--import=" + db}, merge(before, found, false)}, nil
}

// Buku silently skips malformed entries. Check the entire tree before staging it.
func browserTree(data []byte) (int, bool) {
	var snapshot map[string]any
	if !utf8.Valid(data) || json.Unmarshal(data, &snapshot) != nil {
		return 0, false
	}
	roots, ok := snapshot["roots"].(map[string]any)
	if !ok {
		return 0, false
	}
	count := 0
	for key, value := range roots {
		if key == "sync_transaction_version" {
			if _, ok := value.(string); !ok {
				return 0, false
			}
			continue
		}
		root, _ := value.(map[string]any)
		if root["type"] != "folder" || !browserNode(root, &count) {
			return 0, false
		}
	}
	return count, true
}

func browserNode(node map[string]any, count *int) bool {
	if _, ok := node["name"].(string); !ok {
		return false
	}
	switch node["type"] {
	case "url":
		url, _ := node["url"].(string)
		_, hasChildren := node["children"]
		if hasChildren || strings.TrimSpace(url) == "" {
			return false
		}
		*count++
	case "folder":
		children, ok := node["children"].([]any)
		_, hasURL := node["url"]
		if !ok || hasURL {
			return false
		}
		for _, child := range children {
			item, _ := child.(map[string]any)
			if !browserNode(item, count) {
				return false
			}
		}
	default:
		return false
	}
	return true
}
