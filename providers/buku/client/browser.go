package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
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
	var snapshot struct{ Roots map[string]json.RawMessage }
	if json.Unmarshal(data, &snapshot) != nil || snapshot.Roots == nil {
		return step{}, &CodeError{Code: CodeInputInvalid, Detail: input}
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
