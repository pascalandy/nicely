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
	here, err := os.Getwd()
	if err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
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
		// qsv spells the path in full, or from the current folder, such as ../../tmp/x/in0/a.csv or x/in0/a.csv.
		// The name of the private folder is unique, so each path that holds it stands for this input.
		end := regexp.QuoteMeta(strings.TrimPrefix(private, filepath.Dir(j.ws.dir)+string(filepath.Separator)))
		near, err := filepath.Rel(here, private)
		if err != nil {
			near = private
		}
		spelled := regexp.MustCompile(regexp.QuoteMeta(near) + `|(?:\.\./)*` + regexp.QuoteMeta(private) + "|" + `(?:\.\./)*` + regexp.QuoteMeta(strings.TrimPrefix(private, "/")) + "|" + `[^'"\s<>()=,;]*` + end)
		fixed = spelled.ReplaceAllLiteral(fixed, []byte(name))
	}
	fixed = bytes.ReplaceAll(fixed, []byte(j.ws.dir+string(filepath.Separator)), nil)
	if err := os.WriteFile(path, fixed, 0o600); err != nil {
		return &RuntimeError{Detail: err.Error()}
	}
	return nil
}
