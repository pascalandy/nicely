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

func countStaged(stage string) (int, error) {
	count := 0
	err := filepath.WalkDir(stage, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fs.ErrInvalid
		}
		count++
		return nil
	})
	return count, err
}

func copiesMatch(allCopy bool, res Result, count int) bool {
	if res.copyEvents > 0 && count != res.copyEvents {
		return false
	}
	if count == 0 && (res.copyEvents > 0 || (allCopy && res.Count > 0)) {
		return false
	}
	if count > 0 && res.copyEvents == 0 && !allCopy {
		return false
	}
	if allCopy && count != res.Count {
		return false
	}
	return true
}

const maxCopyAttempts = 10000

func publishCopies(stage string, lines []string) (int, error) {
	return publishCopiesLimit(stage, lines, maxCopyAttempts)
}

func publishCopiesLimit(stage string, lines []string, maxAttempts int) (int, error) {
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
		for i, line := range lines {
			lines[i] = strings.ReplaceAll(line, path, filepath.Join(base, name))
		}
		return nil
	})
	return published, err
}
