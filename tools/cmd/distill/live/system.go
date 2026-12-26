package live

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"syscall"
)

// settingsDirs are the only folders of /etc that a plan can show in the sandbox, read-only.
// Java reads the first one, and fails without it. A folder added here widens what a proof depends on.
var settingsDirs = []string{"/etc/java-openjdk"}

// settingsOwner is root. A folder that the caller can write is not a setting of the system.
var settingsOwner uint32

// settingsOf fingerprints the whole tree of each folder that the tested revision names.
// So the receipt covers the settings that the program read, as it covers the fixtures.
func settingsOf(p Plan) (map[string]string, error) {
	sums := map[string]string{}
	for _, dir := range p.Settings {
		if _, twice := sums[dir]; twice || !slices.Contains(settingsDirs, dir) {
			return nil, fmt.Errorf("%q: a plan can name once each of these settings: %q", dir, settingsDirs)
		}
		sum := sha256.New()
		// WalkDir gives a fixed order and follows no link. A link is neither a folder nor a regular file, so it is refused.
		if err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			stat, ok := info.Sys().(*syscall.Stat_t)
			if !ok || path == dir && !info.IsDir() || stat.Uid != settingsOwner || info.Mode().Perm()&0o022 != 0 || !info.IsDir() && !info.Mode().IsRegular() {
				return fmt.Errorf("%s: settings hold only plain files that the system owns", path)
			}
			content := "folder"
			if !info.IsDir() {
				if content, err = fileHash(path); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(sum, "%q %s\n", path, content)
			return err
		}); err != nil {
			return nil, err
		}
		sums[dir] = fmt.Sprintf("%x", sum.Sum(nil))
	}
	return sums, nil
}

// inputsUnchanged reads the inputs again after the run.
func inputsUnchanged(p Plan, before map[string]string) error {
	if after, err := inputsOf(p); err != nil || !maps.Equal(after, before) {
		return fmt.Errorf("the settings of the system changed during execution")
	}
	return nil
}
