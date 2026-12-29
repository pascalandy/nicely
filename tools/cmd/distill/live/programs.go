package live

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// LookupTrusted checks trusted system folders before falling back to PATH.
func LookupTrusted(executable string) (string, error) {
	return lookupTrustedIn(trustedDirs, executable)
}

func lookupTrustedIn(dirs []string, executable string) (string, error) {
	if programName.MatchString(executable) {
		for _, dir := range dirs {
			candidate := filepath.Join(dir, executable)
			info, err := os.Stat(candidate)
			if err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
				return candidate, nil
			}
		}
	}
	return exec.LookPath(executable)
}

// Companion identifies in a receipt a second program that the provider can call.
type Companion struct{ Version, SHA256 string }

// installed is one program on the PATH of the provider, with the bytes that the runner checked.
type installed struct{ name, version, path, hash string }

// programsOf gives the approved program first, then each second program of the approved inventory.
// Each one passes the same checks. The plan gives a path for a name, and cannot add a name.
func programsOf(b Binding, p Plan) ([]installed, error) {
	for name := range p.Programs {
		if _, ok := b.Programs[name]; !ok {
			return nil, fmt.Errorf("%q: the approved inventory does not name this program", name)
		}
	}
	list := []installed{{name: b.Executable, version: b.Version, path: p.Program}}
	for _, name := range slices.Sorted(maps.Keys(b.Programs)) {
		if name == b.Executable || b.Programs[name] == "" {
			return nil, fmt.Errorf("%q: a second program needs its own name and version", name)
		}
		list = append(list, installed{name: name, version: b.Programs[name], path: p.Programs[name]})
	}
	for i := range list {
		one := &list[i]
		if err := safeLocal(Binding{Executable: one.name}, Plan{Program: one.path}); err != nil {
			return nil, err
		}
		path, err := filepath.EvalSymlinks(one.path)
		if err != nil {
			return nil, fmt.Errorf("supply the resolved upstream executable")
		}
		if err := confined(path); err != nil {
			return nil, err
		}
		one.path = path
		if one.hash, err = fileHash(path); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// link makes the only folder on the PATH of the provider. It holds the approved programs and no other one.
func link(dir string, list []installed) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	for _, one := range list {
		if err := os.Symlink(one.path, filepath.Join(dir, one.name)); err != nil {
			return err
		}
	}
	return nil
}

func unchanged(list []installed) error {
	for _, one := range list {
		if after, err := fileHash(one.path); err != nil || after != one.hash {
			return fmt.Errorf("%s: upstream executable changed during execution", one.name)
		}
	}
	return nil
}

// identify writes the second programs in each receipt.
// It also names each program that the manifest declares and the inventory does not.
// The runner keeps such a program off the PATH, but a provider can still find it beside another one in /usr.
func (r *Report) identify(list []installed, undeclared []string) {
	r.Undeclared = undeclared
	for i := range r.Receipts {
		r.Receipts[i].Undeclared = undeclared
		for _, one := range list[1:] {
			if r.Receipts[i].Programs == nil {
				r.Receipts[i].Programs = map[string]Companion{}
			}
			r.Receipts[i].Programs[one.name] = Companion{one.version, one.hash}
		}
	}
}

func undeclared(manifest []byte, b Binding) ([]string, error) {
	var declared struct{ Programs map[string]struct{} }
	if err := toml.Unmarshal(manifest, &declared); err != nil {
		return nil, fmt.Errorf("read the pinned manifest: %w", err)
	}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(declared.Programs)) {
		if _, ok := b.Programs[name]; !ok && name != b.Executable {
			names = append(names, name)
		}
	}
	return names, nil
}

// companions reads the current bytes of each second program, to compare them with a saved receipt.
func companions(b Binding, p Plan) (map[string]Companion, error) {
	current := map[string]Companion{}
	for name, version := range b.Programs {
		path, err := filepath.EvalSymlinks(p.Programs[name])
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(path); err != nil || info.Mode()&0o111 == 0 {
			return nil, fmt.Errorf("%s: not an executable", name)
		}
		sum, err := fileHash(path)
		if err != nil {
			return nil, err
		}
		current[name] = Companion{version, sum}
	}
	return current, nil
}
