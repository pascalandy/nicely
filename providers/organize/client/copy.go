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
func stageCopies(data []byte, dir, configPath string) (string, error) {
	var cfg config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return "", err
	}
	stage := ""
	for _, rule := range cfg.Rules {
		for _, action := range rule.Actions {
			dest, ok := action["copy"]
			if !ok {
				continue
			}
			if stage == "" {
				base, err := filepath.EvalSymlinks(dir)
				if err != nil {
					return "", err
				}
				base, err = filepath.Abs(base)
				if err != nil {
					return "", err
				}
				stage, err = os.MkdirTemp(base, ".ncly-organize-")
				if err != nil {
					return "", err
				}
			}
			action["copy"] = filepath.Join(filepath.Base(stage), dest)
		}
	}
	if stage == "" {
		return "", nil
	}
	staged, err := yaml.Marshal(cfg)
	if err == nil {
		err = os.WriteFile(configPath, staged, 0o600)
	}
	return stage, err
}

func publishCopies(stage string, lines []string) error {
	base := filepath.Dir(stage)
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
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
		for n := 2; ; n++ {
			err = root.Link(filepath.Join(filepath.Base(stage), rel), name)
			if !errors.Is(err, fs.ErrExist) {
				break
			}
			ext := filepath.Ext(rel)
			name = strings.TrimSuffix(rel, ext) + " " + strconv.Itoa(n) + ext
		}
		if err != nil {
			return err
		}
		for i, line := range lines {
			lines[i] = strings.ReplaceAll(line, path, filepath.Join(base, name))
		}
		return nil
	})
}
