package client

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

// content is what unrar wrote into a private folder. The names come parents first.
type content struct {
	names   []string
	folders map[string]fs.FileInfo
	// before holds each planned file as it was before the work, and was the ones that get replaced.
	before, was        map[string]fs.FileInfo
	files, links, dirs int
	bytes              int64
	// changed counts the seeds that unrar replaced.
	changed int
}

// scan lists the private folder, and opens each folder so that the caller can read and remove its content.
// It drops each seed that unrar left as it was. filepath.WalkDir also accepts a folder name that is no UTF-8.
func scan(stage string, seeds map[string]time.Time) (content, error) {
	got := content{folders: map[string]fs.FileInfo{}}
	err := filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == stage {
			return err
		}
		name := strings.TrimPrefix(path, stage+"/")
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch d.Type() {
		case fs.ModeDir:
			got.dirs++
			got.folders[name] = info
			if err := os.Chmod(path, 0o700); err != nil { //nolint:gosec // A folder needs its execute bit.
				return err
			}
		case fs.ModeSymlink:
			got.links++
		case 0:
			if seed, ok := seeds[name]; ok && info.Size() == 0 && info.ModTime().Equal(seed) {
				return os.Remove(path)
			}
			got.files++
			got.bytes += info.Size()
		default:
			return fail(CodeUnsafeEntry, name)
		}
		if _, ok := seeds[name]; ok {
			got.changed++
		}
		got.names = append(got.names, name)
		return nil
	})
	got.dropSeeded(seeds)
	var own *Error
	if err != nil && !errors.As(err, &own) {
		err = broken(err.Error())
	}
	return got, err
}

// dropSeeded leaves out each folder that only held seeds. It exists already, and nothing new goes in it.
func (got *content) dropSeeded(seeds map[string]time.Time) {
	keep := map[string]bool{}
	made := map[string]bool{}
	for name := range seeds {
		for up := path.Dir(name); up != "."; up = path.Dir(up) {
			made[up] = true
		}
	}
	for _, name := range slices.Backward(got.names) {
		if _, folder := got.folders[name]; !folder || !made[name] || keep[name] {
			keep[name], keep[path.Dir(name)] = true, true
		}
	}
	got.names = slices.DeleteFunc(got.names, func(name string) bool { return !keep[name] })
	for name := range got.folders {
		if !keep[name] {
			delete(got.folders, name)
			got.dirs--
		}
	}
}

// discard removes a private folder, also when the archive made one of its folders read-only.
func discard(dir string) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, _ error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(path, 0o700) //nolint:gosec // A folder needs its execute bit.
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// inFolder gives produce a private folder inside folder, then publishes the names that produce returns.
// It creates folder when it is missing. A failure takes back each new file and folder of this call.
// os.Root keeps each write inside folder, even through a link that was there before.
func inFolder(folder string, produce func(stage string) (content, error)) (err error) {
	made := false
	if err := os.Mkdir(folder, 0o777); err == nil {
		made = true
	} else if !errors.Is(err, fs.ErrExist) {
		return outputError(folder, err)
	}
	defer func() {
		if made && err != nil {
			_ = os.Remove(folder)
		}
	}()
	root, err := os.OpenRoot(folder)
	if err != nil {
		return outputError(folder, err)
	}
	defer func() { _ = root.Close() }()
	real, err := filepath.EvalSymlinks(folder)
	if err == nil {
		real, err = filepath.Abs(real)
	}
	if err != nil {
		return outputError(folder, err)
	}
	stage := ".ncly-" + rand.Text()
	if err := root.Mkdir(stage, 0o700); err != nil {
		return outputError(folder, err)
	}
	private := real + "/" + stage
	defer discard(private)
	if err := root.Mkdir(stage+"/files", 0o777); err != nil {
		return outputError(folder, err)
	}
	// The mode of this new folder shows the umask of the caller, which unrar ignores.
	open, err := root.Stat(stage + "/files")
	if err != nil {
		return outputError(folder, err)
	}
	got, err := produce(private + "/files")
	if err != nil {
		return err
	}
	p := publication{root: root, stage: stage + "/files/", got: got, open: open.Mode().Perm()}
	if name, err := p.run(); err != nil {
		for _, name := range slices.Backward(p.made) {
			_ = root.Remove(name)
		}
		if errors.Is(err, fs.ErrExist) {
			err = platform.ErrOutputChanged
		}
		return outputError(strings.TrimSuffix(folder, "/")+"/"+name, err)
	}
	return nil
}

type publication struct {
	root  *os.Root
	stage string
	got   content
	open  fs.FileMode
	made  []string
}

// run makes the new files first, so that a failure there can take everything back. It names the path that failed.
func (p *publication) run() (string, error) {
	for _, name := range p.got.names {
		if p.got.was[name] == nil {
			if err := p.create(name); err != nil {
				return name, err
			}
		}
	}
	for _, name := range p.got.names {
		was := p.got.was[name]
		if was == nil {
			continue
		}
		now, err := p.root.Lstat(name)
		if err != nil || !platform.Unchanged(was, now) {
			return name, platform.ErrOutputChanged
		}
		if err := p.mode(name, was); err != nil {
			return name, err
		}
		// stagedreplace: Observe before the version probe and listing, then recheck the rooted file before setting the staged mode.
		if err := p.root.Rename(p.stage+name, name); err != nil {
			return name, err
		}
		delete(p.got.was, name)
		if platform.HasLinks(was) {
			for next, before := range p.got.was {
				p.got.was[next] = platform.AfterReplace(p.root.Name()+"/"+next, before, was)
			}
		}
	}
	// A folder gets its mode and its time last, children first, because it may refuse writes.
	for _, name := range slices.Backward(p.made) {
		if info := p.got.folders[name]; info != nil {
			if err := errors.Join(p.root.Chmod(name, info.Mode().Perm()&p.open), p.root.Chtimes(name, info.ModTime(), info.ModTime())); err != nil {
				return name, err
			}
		}
	}
	return "", nil
}

// mode gives a file the mode of the file that it replaces, or the one of the archive under the umask.
func (p *publication) mode(name string, was fs.FileInfo) error {
	info, err := p.root.Lstat(p.stage + name)
	if err != nil || !info.Mode().IsRegular() {
		return err
	}
	mode := info.Mode().Perm() & p.open
	if was != nil && was.Mode().IsRegular() {
		mode = was.Mode().Perm()
	}
	return p.root.Chmod(p.stage+name, mode)
}

// create moves one new name out of the private folder. A link fails on an occupied name.
func (p *publication) create(name string) error {
	info, err := p.root.Lstat(p.stage + name)
	if err != nil {
		return err
	}
	switch info.Mode().Type() {
	case fs.ModeDir:
		if old, err := p.root.Stat(name); err == nil && old.IsDir() {
			return nil
		}
		err = p.root.Mkdir(name, 0o700)
	case fs.ModeSymlink:
		var to string
		if to, err = p.root.Readlink(p.stage + name); err == nil {
			err = p.root.Symlink(to, name)
		}
	default:
		if err = p.mode(name, nil); err == nil {
			err = p.root.Link(p.stage+name, name)
		}
	}
	if err == nil {
		p.made = append(p.made, name)
	}
	return err
}
