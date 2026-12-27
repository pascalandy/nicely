package client

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Bun writes trailing commas. No strings in the supported lock format
// contain quotes or escapes, so reject escapes before removing commas.
var trailing = regexp.MustCompile(`,(\s*[}\]])`)

func (p project) lock(dir string, required bool) bool {
	b, err := os.ReadFile(filepath.Join(dir, "bun.lock"))
	if errors.Is(err, fs.ErrNotExist) {
		return !required || len(p.packages) == 0
	}
	if err != nil || strings.Contains(string(b), `\`) {
		return false
	}
	root := document(trailing.ReplaceAll(b, []byte("$1")))
	work, _ := root["workspaces"].(object)
	main, _ := work[""].(object)
	deps, _ := main["dependencies"].(object)
	pkgs, _ := root["packages"].(object)
	if len(root) != 4 || root["lockfileVersion"] != json.Number("2") || root["configVersion"] != json.Number("1") || len(work) != 1 || len(main) != 2 || main["name"] != p.manifest["name"] || len(deps) != len(p.packages) || len(pkgs) != len(deps) {
		return false
	}
	for name, d := range p.packages {
		row, _ := pkgs[name].([]any)
		if deps[name] != d.ref || len(row) != 3 || row[0] != name+"@"+strings.TrimPrefix(d.ref, "file:") || row[2] != d.integrity {
			return false
		}
		attrs, ok := row[1].(object)
		if !ok || len(attrs) > 1 || len(attrs) == 1 && attrs["hasInstallScript"] != true {
			return false
		}
	}
	return true
}
