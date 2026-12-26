package client

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// copySet copies or renames every file of a dataset, such as the parts of a shapefile.
func copySet(s *session, t *task) error {
	source := local(t.inputs[0])
	if extension(source) != extension(t.output) {
		return invalid("same-format", "the output needs the extension %q of the input", extension(source))
	}
	if t.Verb == "dataset rename" {
		list, err := s.identify([]string{source})
		if err != nil {
			return err
		}
		if len(list) != 1 || len(list[0].Files) == 0 {
			return drift("no list of files")
		}
		private := filepath.Join(s.dir, "from")
		if err := os.Mkdir(private, 0o700); err != nil {
			return err
		}
		for _, path := range list[0].Files {
			was, err := os.Lstat(path)
			if err != nil {
				return err
			}
			if !was.Mode().IsRegular() || filepath.Dir(path) != filepath.Dir(source) {
				return invalid("input", "%q is not a plain file beside the dataset", path)
			}
			if err := copyFile(path, filepath.Join(private, filepath.Base(path))); err != nil {
				return err
			}
			t.moved = append(t.moved, File{Path: path, was: was})
		}
		source = filepath.Join(private, filepath.Base(source))
	}
	if _, err := s.gdal(append(strings.Fields(t.Verb), "--source="+source, "--destination="+t.result)...); err != nil {
		return err
	}
	list, err := s.identify([]string{t.result})
	if err != nil {
		return err
	}
	if len(list) != 1 || list[0].Driver == "" {
		return drift("the copy is no dataset")
	}
	t.facts = Facts{"files_in_dataset": len(list[0].Files)}
	return nil
}

// copyPath copies or moves a file, or copies a folder.
func copyPath(s *session, t *task) error {
	source := local(t.inputs[0])
	args := strings.Fields(t.Verb)
	if t.on("recursive") {
		args = append(args, "--recursive")
	}
	if t.Verb == "vsi move" {
		was, err := os.Lstat(t.inputs[0])
		if err != nil {
			return err
		}
		if !was.Mode().IsRegular() {
			return invalid("input", "%q is a link", t.inputs[0])
		}
		private := filepath.Join(s.dir, "from")
		if err := copyFile(source, private); err != nil {
			return err
		}
		t.moved, source = []File{{Path: t.inputs[0], was: was}}, private
	}
	if _, err := s.gdal(append(args, "--source="+source, "--destination="+t.result)...); err != nil {
		return err
	}
	// A source that changed also differs from its copy, so the change is the better reason.
	err := t.equal(local(t.inputs[0]))
	for i := range t.moved {
		if !t.moved[i].unchanged() {
			return &ConflictError{t.moved[i].Path}
		}
	}
	return err
}

// equal compares the result with its source, file by file.
func (t *task) equal(source string) error {
	names := []string{""}
	if t.on("recursive") {
		var err error
		if names, err = tree(source); err == nil {
			source, err = filepath.EvalSymlinks(source)
		}
		if err != nil {
			return invalid("input", "%s", err)
		}
	}
	for _, name := range names {
		a, err := fileDigest(filepath.Join(source, name))
		if err != nil {
			return err
		}
		b, err := fileDigest(filepath.Join(t.result, name))
		if err != nil || a != b {
			return drift("the copy differs from its source")
		}
	}
	t.facts = Facts{"same_content": true}
	return nil
}

// syncPath updates a private copy of the output, so the client knows each change before it makes one.
func syncPath(s *session, t *task) error {
	if _, err := os.Stat(t.output); err == nil {
		if err := copyTree(local(t.output), t.result); err != nil {
			return err
		}
	}
	args := strings.Fields(t.Verb)
	source := local(t.inputs[0])
	if t.on("recursive") {
		args = append(args, "--recursive")
		// With the slash, gdal takes the content of the folder and not the folder itself.
		source = strings.TrimRight(source, "/") + "/"
	}
	args = append(args, t.args...)
	if _, err := s.gdal(append(args, "--source="+source, "--destination="+t.result)...); err != nil {
		return err
	}
	t.facts = Facts{}
	return nil
}

// changed lists the files that a sync adds or changes.
func (t *task) changed() ([]File, error) {
	names, err := tree(t.result)
	if err != nil {
		return nil, err
	}
	var list []File
	for _, name := range names {
		private, path := filepath.Join(t.result, name), strings.TrimRight(t.output, "/")+"/"+name
		now, err := fileDigest(private)
		if err != nil {
			return nil, err
		}
		if old, err := fileDigest(path); err == nil && old == now {
			continue
		}
		dir, _ := filepath.Split(path)
		if _, err := os.Stat(dir); err != nil {
			return nil, invalid("sync-folder", "the folder %q does not exist", dir)
		}
		info, err := os.Stat(private)
		if err != nil {
			return nil, err
		}
		list = append(list, File{Path: path, Bytes: info.Size(), private: private})
	}
	return list, nil
}

// leave ends a move: the content has its new path, so the old name goes. A file that changed during the work stays.
func (t *task) leave() error {
	for i := range t.moved {
		if !t.moved[i].unchanged() {
			return &ConflictError{t.moved[i].Path}
		}
	}
	for _, f := range t.moved {
		if err := os.Remove(platform.FileArg(f.Path)); err != nil {
			return err
		}
	}
	return nil
}

// besideFrames keeps A.TOC in the folder of its frames, because the index names them from its own place.
func besideFrames(r Request, t *task) error {
	dir, name := filepath.Split(t.output)
	a, err := os.Stat(local(t.inputs[0]))
	b, other := os.Stat(local(dir))
	if err != nil || other != nil || !a.IsDir() || !os.SameFile(a, b) || name != "A.TOC" {
		return invalid("contents", "the output must be A.TOC in the folder of the frames")
	}
	return nil
}

func framesIndex(s *session, t *task) error {
	args := append(strings.Fields(t.Verb), t.args...)
	if _, err := s.gdal(append(args, "--input="+local(t.inputs[0]), "--output="+t.result)...); err != nil {
		return err
	}
	list, err := s.identify([]string{t.result})
	if err != nil {
		return err
	}
	if len(list) != 1 || list[0].Driver != "RPFTOC" {
		return drift("the index is no table of contents")
	}
	raw, err := os.ReadFile(t.result)
	if err != nil {
		return err
	}
	frames := regexp.MustCompile(`(?i)[0-9A-Z]{8}\.[A-Z0-9]{3}`).FindAll(raw, -1)
	if len(frames) == 0 {
		return &RefusedError{"the folder holds no CADRG frame"}
	}
	t.facts = Facts{"frames": len(frames)}
	return nil
}
