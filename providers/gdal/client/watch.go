package client

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// watch notes what stands at each path that a set of files or a sync can replace.
func (t *task) watch(update bool) error {
	t.before = map[string]fs.FileInfo{}
	dir, base := filepath.Split(t.output)
	var names []string
	switch {
	case update:
		var err error
		if names, err = tree(t.output); err != nil {
			return invalid("output", "%s", err)
		}
		dir = strings.TrimRight(t.output, "/") + "/"
	case strings.HasPrefix(t.Verb, "dataset "):
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		entries, err := os.ReadDir(dir + ".")
		if err != nil {
			return invalid("output", "%s", err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), stem) {
				names = append(names, e.Name())
			}
		}
	}
	for _, name := range names {
		if info, err := os.Lstat(dir + name); err == nil {
			t.before[dir+name] = info
		}
	}
	return nil
}

// disturbed reports whether a path changed since watch.
func (t *task) disturbed(path string) bool {
	now, err := os.Lstat(path)
	was := t.before[path]
	return (err == nil) != (was != nil) || err == nil && !same(was, now)
}

var located = regexp.MustCompile(`<(SRS|GeoTransform|GCPList|NoDataValue|Scale|Offset)[ >]`)

// sidecar says when a file beside the input holds facts that gdal does not read here. gdal would also write its statistics there.
func (s *session) sidecar(path string) {
	if raw, err := os.ReadFile(path + ".aux.xml"); err == nil && located.Match(raw) {
		s.tell("sidecar", map[string]any{"Path": provider.Display(path + ".aux.xml")})
	}
}

// losses says what the format of the output cannot hold.
func (s *session) losses(t *task) {
	switch {
	case t.driver == "PNG" || t.driver == "JPEG":
		s.tell("no-position", nil)
	case t.driver == "CSV" && count(t.facts["vertices"]) > 0:
		s.tell("no-crs", nil)
	}
}
