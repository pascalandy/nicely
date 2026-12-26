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

// exactSysFS refuses the key in another case, which encoding/json would accept.
func exactSysFS(data []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	for key := range keys {
		if strings.EqualFold(key, "SysFS") && key != "SysFS" {
			return fmt.Errorf("%q: write the key as SysFS", key)
		}
	}
	return nil
}

// holds reports whether a name of the plan is the folder, or lies in it.
func (s sysFolder) holds(name string) bool {
	return s != "" && strings.HasPrefix(strings.TrimSuffix(name, "/")+"/", string(s)+"/")
}

// check wants a fixture folder with a file. The command sees that folder only at /sys.
// So no model and no expected file can be in it. A file that is never in the assertion folder would prove an absence.
func (s sysFolder) check(p pinnedPlan) error {
	if s == "" {
		return nil
	}
	for name := range p.Models {
		if s.holds(name) {
			return fmt.Errorf("%s: SysFS %q holds fixtures only, and no model", name, s)
		}
	}
	for _, c := range p.Cases {
		for _, a := range c.Assertions {
			for name := range a.Expected.Files {
				if s.holds(name) {
					return fmt.Errorf("%s/%s: expect no file in SysFS %q, which the command sees only at /sys", a.Job, a.ID, s)
				}
			}
		}
	}
	if fixtureName.MatchString(string(s)) {
		for name := range p.Fixtures {
			if s.holds(name) && !strings.HasSuffix(name, "/") && name != string(s) {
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
	if !fixtureName.MatchString(string(s)) {
		return nil, fmt.Errorf("SysFS needs one top-level fixture folder name")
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
	maps.DeleteFunc(writable, func(name, _ string) bool { return s.holds(name) })
	return append(args, "--ro-bind", source, "/sys"), nil
}
