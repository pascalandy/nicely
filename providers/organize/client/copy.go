package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Organize copies the source mode after creation. Keep the copies inside a
// private directory until they have been made private themselves.
func stageCopies(data []byte, dir, configPath string) (string, bool, error) {
	var cfg config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return "", false, err
	}
	stage := ""
	allCopy := len(cfg.Rules) > 0
	for _, rule := range cfg.Rules {
		ruleHasCopy := false
		for _, action := range rule.Actions {
			dest, ok := action["copy"]
			if !ok {
				continue
			}
			ruleHasCopy = true
			if stage == "" {
				base, err := filepath.EvalSymlinks(dir)
				if err != nil {
					return "", false, err
				}
				base, err = filepath.Abs(base)
				if err != nil {
					return "", false, err
				}
				stage, err = os.MkdirTemp(base, ".ncly-organize-")
				if err != nil {
					return "", false, err
				}
			}
			action["copy"] = filepath.Join(filepath.Base(stage), dest)
		}
		if !ruleHasCopy {
			allCopy = false
		}
	}
	if stage == "" {
		return "", false, nil
	}
	staged, err := yaml.Marshal(cfg)
	if err == nil {
		err = os.WriteFile(configPath, staged, 0o600)
	}
	return stage, allCopy, err
}

func stagedCopyDest(stage, msg string) (string, bool) {
	dst, ok := strings.CutPrefix(msg, "Copy to ")
	if !ok || dst == "" || strings.HasSuffix(dst, "/") || strings.HasSuffix(dst, string(filepath.Separator)) {
		return "", false
	}
	clean := filepath.Clean(dst)
	if dir, err := filepath.EvalSymlinks(filepath.Dir(clean)); err == nil {
		rel, err := filepath.Rel(stage, filepath.Join(dir, filepath.Base(clean)))
		return rel, err == nil && filepath.IsLocal(rel) && rel != "."
	}
	if rel, err := filepath.Rel(stage, clean); err == nil && filepath.IsLocal(rel) && rel != "." {
		return rel, true
	}
	needle := filepath.Base(stage) + string(filepath.Separator)
	if idx := strings.Index(clean, needle); idx >= 0 {
		prefix := clean[:idx]
		if prefix != "" {
			if pDir, err := filepath.EvalSymlinks(prefix); err != nil || pDir != filepath.Dir(stage) {
				return "", false
			}
		}
		rel := clean[idx+len(needle):]
		if filepath.IsLocal(rel) && rel != "." {
			return rel, true
		}
	}
	return "", false
}

func stagedFiles(stage string) (map[string]bool, error) {
	files := map[string]bool{}
	err := filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fs.ErrInvalid
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		files[rel] = true
		return nil
	})
	return files, err
}

func verifyStagedCopies(allCopy bool, res Result, actual map[string]bool) bool {
	if len(res.copyDests) != len(actual) {
		return false
	}
	expected := make(map[string]bool, len(res.copyDests))
	for _, rel := range res.copyDests {
		if expected[rel] || !actual[rel] {
			return false
		}
		expected[rel] = true
	}
	for rel := range actual {
		if !expected[rel] {
			return false
		}
	}
	if allCopy && len(actual) != res.Count {
		return false
	}
	return true
}

const maxCopyAttempts = 10000

func publishCopies(stage string, lines []string, items []Item) (int, error) {
	return publishCopiesLimit(stage, lines, items, maxCopyAttempts)
}

func publishCopiesLimit(stage string, lines []string, items []Item, maxAttempts int) (int, error) {
	if maxAttempts < 1 {
		return 0, fs.ErrInvalid
	}
	base := filepath.Dir(stage)
	root, err := os.OpenRoot(base)
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	published := 0
	err = filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fs.ErrInvalid
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return err
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
			return err
		}
		name := rel
		var linkErr error
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			linkErr = root.Link(filepath.Join(filepath.Base(stage), rel), name)
			if !errors.Is(linkErr, fs.ErrExist) {
				break
			}
			ext := filepath.Ext(rel)
			name = strings.TrimSuffix(rel, ext) + " " + strconv.Itoa(attempt+1) + ext
		}
		if linkErr != nil {
			return linkErr
		}
		published++
		final := filepath.Join(base, name)
		stageRel := filepath.Join(filepath.Base(stage), rel)
		rewrite := func(s string) string {
			s = strings.ReplaceAll(s, path, final)
			return strings.ReplaceAll(s, stageRel, name)
		}
		for i, line := range lines {
			lines[i] = rewrite(line)
		}
		for i := range items {
			items[i].Message = rewrite(items[i].Message)
			items[i].Err = rewrite(items[i].Err)
		}
		return nil
	})
	return published, err
}
