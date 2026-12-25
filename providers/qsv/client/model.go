package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// modelFiles counts the files that hold the stored answers of describegpt.
func modelFiles() (int, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, &RuntimeError{Detail: err.Error()}
	}
	entries, err := os.ReadDir(filepath.Join(home, ".qsv-cache", "describegpt"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, &RuntimeError{Detail: err.Error()}
	}
	return len(entries), nil
}

func (j *job) modelDelete() (Result, error) {
	before, err := modelFiles()
	if err != nil {
		return Result{}, err
	}
	if j.req.DryRun {
		return Result{Data: facts{"file_count": before}}, nil
	}
	if !j.req.Force {
		return Result{}, &DeleteRequiredError{Count: before}
	}
	if _, err := j.start(); err != nil {
		return Result{}, err
	}
	after, err := modelFiles()
	if err != nil {
		return Result{}, err
	}
	return Result{Data: facts{"deleted_count": before - after, "remaining_count": after}}, nil
}

// keyLine is a line of viz choropleth --check-geojson-key (sources/qsv-runs.txt).
var keyLine = regexp.MustCompile(`^\s*([0-9]+)/([0-9]+)\s+[0-9.]+%\s+(\S+)`)

func geoKeys(text string) (Result, error) {
	keys, best := []facts{}, 0
	for _, line := range lines(text) {
		m := keyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		matched, _ := strconv.Atoi(m[1])
		values, _ := strconv.Atoi(m[2])
		best = max(best, matched)
		keys = append(keys, facts{"key": m[3], "matched": matched, "values": values})
	}
	if len(keys) == 0 {
		return Result{}, malformed("key report")
	}
	return Result{Data: facts{"keys": keys, "count": len(keys), "best_match": best}, Text: text}, nil
}
