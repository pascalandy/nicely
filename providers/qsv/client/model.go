package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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

// forgotten is a line of describegpt --forget for one phase (sources/qsv-failures.txt).
var forgotten = regexp.MustCompile(`(?m)^(?:(Removed the cached)|No cached) ([A-Z][a-z]+) answer\b`)

// modelForget tries the deletion on a private copy of the stored answers first, because qsv has no list of them.
func (j *job) modelForget() (Result, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Result{}, &RuntimeError{Detail: err.Error()}
	}
	kept, trial := filepath.Join(home, ".qsv-cache", "describegpt"), j.ws.path("tmp", "home", ".qsv-cache", "describegpt")
	entries, err := os.ReadDir(kept)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, &RuntimeError{Detail: err.Error()}
	}
	if err := os.MkdirAll(trial, 0o700); err != nil {
		return Result{}, &RuntimeError{Detail: err.Error()}
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			if err := copyFile(filepath.Join(kept, e.Name()), filepath.Join(trial, e.Name())); err != nil {
				return Result{}, &RuntimeError{Detail: err.Error()}
			}
		}
	}
	forget := func(home string) (int, error) {
		p := j.program(j.argv())
		p.Env["HOME"] = home
		end, err := j.exec(p)
		if err != nil {
			return 0, err
		}
		found := forgotten.FindAllSubmatch(end.Stderr, -1)
		expected := map[string]bool{j.req.Args["phase"]: true}
		if expected["all"] {
			expected = map[string]bool{"dictionary": true, "description": true, "tags": true}
		}
		removed := 0
		for _, m := range found {
			phase := strings.ToLower(string(m[2]))
			if !expected[phase] {
				return 0, malformed("report")
			}
			delete(expected, phase)
			if len(m[1]) > 0 {
				removed++
			}
		}
		if len(expected) != 0 {
			return 0, malformed("report")
		}
		return removed, nil
	}
	count, err := forget(j.ws.path("tmp", "home"))
	switch {
	case err != nil:
		return Result{}, err
	case j.req.DryRun:
		return Result{Data: facts{"answer_count": count}}, nil
	case count == 0:
		return Result{Data: facts{"deleted_count": 0}}, nil
	case !j.req.Force:
		return Result{}, &DeleteRequiredError{Count: count}
	}
	removed, err := forget(home)
	return Result{Data: facts{"deleted_count": removed}}, err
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
