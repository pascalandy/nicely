package live

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"
	"syscall"
)

// The zero value means the key was absent. Decode each occurrence so a second key cannot replace the first.
type sysFolder string

func (s *sysFolder) UnmarshalJSON(data []byte) error {
	if *s != "" {
		return fmt.Errorf("name SysFS only once")
	}
	var name string
	if json.Unmarshal(data, &name) != nil || !fixtureName.MatchString(name) {
		return fmt.Errorf("SysFS needs one top-level fixture folder name")
	}
	*s = sysFolder(name)
	return nil
}

func (s sysFolder) check(fixtures map[string][]byte) error {
	if s == "" {
		return nil
	}
	if fixtureName.MatchString(string(s)) {
		for name := range fixtures {
			if strings.HasPrefix(name, string(s)+"/") && !strings.HasSuffix(name, "/") {
				return nil
			}
		}
	}
	return fmt.Errorf("SysFS %q must name a top-level fixture folder with at least one file", s)
}

// Mount the staged files directly. Only the remaining fixtures get writable copies in each assertion.
func (s sysFolder) mount(args []string, store string, writable map[string]string) ([]string, error) {
	if s == "" {
		return args, nil
	}
	source := filepath.Join(store, string(s))
	if resolved, err := filepath.EvalSymlinks(source); err != nil || resolved != source {
		return nil, fmt.Errorf("SysFS needs a fixture folder with no links in its path")
	}
	if err := filepath.WalkDir(source, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if path == source || !info.Mode().IsRegular() || !ok || stat.Nlink != 1 {
			return fmt.Errorf("SysFS accepts only folders and regular files without links: %s", path)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	maps.DeleteFunc(writable, func(name, _ string) bool { return strings.HasPrefix(name, string(s)+"/") })
	return append(args, "--ro-bind", source, "/sys"), nil
}
