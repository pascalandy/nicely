package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/i18n"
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
	if len(res.copies) != len(actual) {
		return false
	}
	expected := make(map[string]bool, len(res.copies))
	for _, c := range res.copies {
		rel := c.rel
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

type stagedCopy struct {
	rel        string
	item, line int
}

// Organize quotes the staged path in filesystem errors. Keep the cause and
// destination visible even when it reports a relative or escaped parent.
func publicCopyError(stage, text string) string {
	name := filepath.Base(stage)
	text = strings.ReplaceAll(text, name+string(filepath.Separator), "")
	return strings.ReplaceAll(text, name, ".")
}

func (res *Result) withholdCopies(printer *i18n.Printer) {
	for _, c := range res.copies {
		res.failCopy(c, printer.T("organize.copy_unverified"))
	}
}

func (res *Result) failCopy(c stagedCopy, detail string) {
	item := &res.Items[c.item]
	res.Count--
	res.ErrorCount++
	res.Lines[c.line] = strings.TrimSuffix(res.Lines[c.line], item.Message) + detail
	item.Message = ""
	item.Err = detail
}

// Publish in report order. A failed link only invalidates its own match.
func (res *Result) publishCopies(stage string, printer *i18n.Printer) {
	base := filepath.Dir(stage)
	root, openErr := os.OpenRoot(base)
	if openErr == nil {
		defer func() { _ = root.Close() }()
	}
	for _, c := range res.copies {
		item := &res.Items[c.item]
		prefix := strings.TrimSuffix(res.Lines[c.line], item.Message)
		name, err := "", openErr
		if err == nil {
			name, err = publishCopy(root, filepath.Base(stage), c.rel, maxCopyAttempts)
		}
		if err != nil {
			res.failCopy(c, printer.T("organize.runtime"))
			continue
		}
		item.Message = printer.T("organize.copy_destination", map[string]any{"Destination": filepath.Join(base, name)})
		res.Lines[c.line] = prefix + item.Message
	}
}

func publishCopy(root *os.Root, stage, rel string, maxAttempts int) (string, error) {
	if maxAttempts < 1 {
		return "", fs.ErrInvalid
	}
	src := filepath.Join(stage, rel)
	if err := root.Chmod(src, 0o600); err != nil {
		return "", err
	}
	if err := root.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
		return "", err
	}
	name := rel
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err := root.Link(src, name)
		if !errors.Is(err, fs.ErrExist) {
			return name, err
		}
		ext := filepath.Ext(rel)
		name = strings.TrimSuffix(rel, ext) + " " + strconv.Itoa(attempt+1) + ext
	}
	return "", fs.ErrExist
}
