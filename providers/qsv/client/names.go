package client

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// restoreNames gives each private path in a result the name that the caller typed.
// qsv writes the path of an input in a load script, a description, and a chart page. The rows of a data file never change.
func (j *job) restoreNames(path string) error {
	script := strings.Contains(j.op.Call, " --dump ")
	if !script && j.op.Kind != JSON && j.op.Kind != Chart {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
	if !bytes.Contains(data, []byte(filepath.Base(j.ws.dir))) {
		return nil
	}
	fixed := data
	for private, name := range j.staged {
		if script {
			name = strings.ReplaceAll(name, "'", "''")
		} else {
			quoted, err := json.Marshal(name)
			if err != nil {
				return &RuntimeError{Detail: err.Error()}
			}
			name = strings.Trim(string(quoted), `"`)
		}
		// The SQLite script holds a path relative to the current folder, such as ../../tmp/x/in0/a.csv.
		// It is shorter when both folders share a parent, such as ../x/in0/a.csv.
		end := regexp.QuoteMeta(strings.TrimPrefix(private, filepath.Dir(j.ws.dir)))
		spelled := regexp.MustCompile(`(?:(?:\.\./)+|/)` + regexp.QuoteMeta(strings.TrimPrefix(private, "/")) + `|\.\.(?:/[^'"\s]*)?` + end)
		fixed = spelled.ReplaceAllLiteral(fixed, []byte(name))
	}
	fixed = bytes.ReplaceAll(fixed, []byte(j.ws.dir+string(filepath.Separator)), nil)
	if err := os.WriteFile(path, fixed, 0o600); err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
	return nil
}
