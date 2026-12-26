package client

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// inspect opens the result again, and reads every pixel, feature, or value that it can count.
func (s *session) inspect(t *task) error {
	var err error
	switch t.out {
	case raster:
		if t.facts, err = s.raster(t.result, false); err == nil && t.Verb == "raster convert" {
			var before Facts
			if before, err = s.raster(local(t.inputs[0]), false); err == nil {
				t.facts["same_pixels"] = slices.Equal(before["checksums"].([]int64), t.facts["checksums"].([]int64))
			}
		}
	case vector:
		if t.facts, err = s.vector(t.result, false); err == nil && t.Verb == "vector convert" {
			var before Facts
			if before, err = s.vector(local(t.inputs[0]), false); err == nil {
				t.facts["same_features"] = before["features"] == t.facts["features"] && before["vertices"] == t.facts["vertices"]
			}
		}
		if err == nil && t.Verb == "vector rename-layer" {
			var before Facts
			if before, err = s.vector(local(t.inputs[0]), false); err == nil {
				t.facts["layers_renamed"] = 0
				for _, name := range t.facts["layer_names"].([]string) {
					if !slices.Contains(before["layer_names"].([]string), name) {
						t.facts["layers_renamed"] = count(t.facts["layers_renamed"]) + 1
					}
				}
			}
		}
	case cube:
		t.facts, err = s.cube(t.result, true)
	case folder:
		if t.Verb == "driver openfilegdb repack" {
			t.facts, err = s.vector(t.result, false)
			break
		}
		t.facts, err = s.parts(t)
	}
	return err
}

// parts opens each file of a folder result.
func (s *session) parts(t *task) (Facts, error) {
	facts := Facts{}
	files, err := tree(t.result)
	if err != nil {
		return nil, err
	}
	features := 0
	for _, name := range files {
		path := filepath.Join(t.result, name)
		switch {
		case t.Verb == "raster tile" && slices.Contains([]string{".png", ".jpg", ".webp"}, extension(name)):
			if _, err := s.raster(path, false); err != nil {
				return nil, err
			}
			facts["tiles"] = count(facts["tiles"]) + 1
		case t.Verb == "vector partition":
			part, err := s.vector(path, false)
			if err != nil {
				return nil, err
			}
			features += part["features"].(int)
			facts["parts"], facts["features"] = count(facts["parts"])+1, features
		}
	}
	if len(facts) == 0 {
		return nil, &RefusedError{"the call made no tile and no part"}
	}
	return facts, nil
}

func count(v any) int { n, _ := v.(int); return n }

// tree lists the regular files under a folder. Any other kind of entry is an error.
func tree(root string) ([]string, error) {
	var list []string
	// The real path keeps its meaning when Join cleans it.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return &fs.PathError{Op: "read", Path: path, Err: fs.ErrInvalid}
		}
		name, err := filepath.Rel(root, path)
		list = append(list, name)
		return err
	})
	return list, err
}

// collect lists what the job left in the private folder. One file is the rule, and a set of files belongs to a few commands.
func (t *task) collect(whole bool) ([]File, error) {
	// The folder stays as the caller wrote it, because a cleaned path can name another one.
	root := t.stage
	target, _ := filepath.Split(t.output)
	if whole {
		root, target = t.result, strings.TrimRight(t.output, "/")+"/"
	}
	if t.Verb == "vsi sync" && t.on("recursive") && !whole {
		return t.changed()
	}
	names, err := tree(root)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, drift("no output file")
	}
	if set := strings.HasPrefix(t.Verb, "dataset "); !whole && !set && (len(names) != 1 || names[0] != filepath.Base(t.output)) {
		return nil, &RefusedError{"the options made more files than the output: " + strings.Join(names, ", ")}
	}
	list := make([]File, len(names))
	for i, name := range names {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		list[i] = File{Path: target + name, Bytes: info.Size(), private: filepath.Join(root, name)}
	}
	return list, nil
}
