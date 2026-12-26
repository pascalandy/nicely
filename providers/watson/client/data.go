package client

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	framesFile = "frames"
	stateFile  = "state"
	configFile = "config"
	sizeLimit  = 64_000_000
)

// Frame is one recorded time.
type Frame struct {
	ID      string   `json:"id"`
	Project string   `json:"project"`
	Tags    []string `json:"tags"`
	Start   string   `json:"start"`
	Stop    string   `json:"stop"`
	Seconds int64    `json:"seconds"`

	From int64 `json:"-"`
	To   int64 `json:"-"`
}

// Timer is the project that runs now.
type Timer struct {
	Project string   `json:"project"`
	Tags    []string `json:"tags"`
	Start   string   `json:"start"`
	Seconds int64    `json:"seconds"`

	From int64 `json:"-"`
}

func same(a, b Frame) bool {
	return a.ID == b.ID && a.From == b.From && a.To == b.To && a.Project == b.Project && slices.Equal(a.Tags, b.Tags)
}

// snapshot is what a data folder holds at one moment. A missing file has nil bytes.
type snapshot struct {
	folder string
	exists bool
	raw    map[string][]byte
	frames []Frame
	timer  *Timer
}

// Folder gives the data folder: the one of the caller, else the one that Watson picks.
func Folder(given string) (string, error) {
	if given != "" {
		return given, nil
	}
	if dir := os.Getenv("WATSON_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", &UsageError{Field: "data", Detail: err.Error()}
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "watson"), nil
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "watson"), nil
	}
	return filepath.Join(home, ".config", "watson"), nil
}

// load reads the files of a data folder. mustExist refuses a folder that is missing.
func load(folder string, mustExist bool) (*snapshot, error) {
	s := &snapshot{folder: folder, raw: map[string][]byte{}, frames: []Frame{}}
	info, err := os.Stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !mustExist:
		return s, nil
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return nil, fileError(folder, CodeFolderNotFound, err)
	case err != nil:
		// A link loop, a name that is too long, or a file in place of a parent.
		return nil, &UsageError{Field: "data", Detail: "not a folder: " + folder}
	case !info.IsDir():
		return nil, &UsageError{Field: "data", Detail: "not a folder: " + folder}
	}
	s.exists = true
	for _, name := range []string{framesFile, stateFile, configFile} {
		path := folder + "/" + name
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if s.raw[name], err = readFile(path, "data"); err != nil {
			return nil, err
		}
	}
	var good bool
	if s.frames, good = parseFrames(s.raw[framesFile]); !good {
		return nil, &SubjectError{Code: CodeInvalidData, Subject: folder + "/" + framesFile}
	}
	if s.timer, good = parseState(s.raw[stateFile]); !good {
		return nil, &SubjectError{Code: CodeInvalidData, Subject: folder + "/" + stateFile}
	}
	return s, nil
}

// readFile reads a file of the data folder, or the input of a merge. A data file is there, so only a broken link is missing.
func readFile(path, field string) ([]byte, error) {
	missing := CodeInvalidData
	if field == "input" {
		missing = CodeFileNotFound
	}
	if err := platform.CheckRegularInput(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil, fileError(path, missing, err)
		}
		return nil, &UsageError{Field: field, Detail: err.Error()}
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > sizeLimit {
		return nil, &UsageError{Field: field, Detail: "the file is larger than 64 MB: " + path}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fileError(path, missing, err)
	}
	return raw, nil
}

var wholeID = regexp.MustCompile(`^[0-9A-Za-z]+$`)

// parseFrames reads rows of start, stop, project, ID, tags, and change time, as Frame.dump of Watson writes them.
// Only a missing file has nil bytes. Watson never writes an empty one, so its content is lost.
func parseFrames(raw []byte) ([]Frame, bool) {
	frames, seen := []Frame{}, map[string]bool{}
	if raw == nil {
		return frames, true
	}
	var rows [][]json.RawMessage
	if !utf8.Valid(raw) || json.Unmarshal(raw, &rows) != nil || rows == nil {
		return nil, false
	}
	for _, row := range rows {
		if len(row) < 4 || len(row) > 6 {
			return nil, false
		}
		var from, to, changed *int64
		var project, id *string
		var tags []*string
		for i, into := range []any{&from, &to, &project, &id, &tags, &changed} {
			if i < len(row) && json.Unmarshal(row[i], into) != nil {
				return nil, false
			}
		}
		if from == nil || to == nil || project == nil || id == nil || !wholeID.MatchString(*id) || *to < *from || seen[*id] {
			return nil, false
		}
		names, good := texts(tags)
		if !good {
			return nil, false
		}
		seen[*id] = true
		frames = append(frames, Frame{
			ID: *id, Project: *project, Tags: names, From: *from, To: *to,
			Start: stamp(*from), Stop: stamp(*to), Seconds: *to - *from,
		})
	}
	return frames, true
}

// texts refuses a null, which Go would read as an empty text and which stops Watson later.
func texts(list []*string) ([]string, bool) {
	found := make([]string, len(list))
	for i, text := range list {
		if text == nil {
			return nil, false
		}
		found[i] = *text
	}
	return found, true
}

func parseState(raw []byte) (*Timer, bool) {
	if raw == nil {
		return nil, true
	}
	var state map[string]json.RawMessage
	if !utf8.Valid(raw) || json.Unmarshal(raw, &state) != nil {
		return nil, false
	}
	if _, runs := state["project"]; !runs {
		return nil, true
	}
	var project *string
	var start *int64
	var tags []*string
	if json.Unmarshal(state["project"], &project) != nil || json.Unmarshal(state["start"], &start) != nil || project == nil || start == nil {
		return nil, false
	}
	if list, given := state["tags"]; given && json.Unmarshal(list, &tags) != nil {
		return nil, false
	}
	names, good := texts(tags)
	if !good {
		return nil, false
	}
	return &Timer{
		Project: *project, Tags: names, From: *start, Start: stamp(*start), Seconds: max(0, time.Now().Unix()-*start),
	}, true
}

// find resolves an ID or the start of one. Watson itself takes the first match, also when there are several.
func (s *snapshot) find(id string) (Frame, error) {
	if !wholeID.MatchString(id) {
		return Frame{}, &UsageError{Field: "id", Detail: "not a frame ID: " + id}
	}
	var found []Frame
	for _, f := range s.frames {
		if f.ID == id {
			found = []Frame{f}
			break
		}
		if strings.HasPrefix(f.ID, id) {
			found = append(found, f)
		}
	}
	code := contract.Code("")
	switch {
	case len(found) == 0:
		code = CodeFrameNotFound
	case len(found) > 1:
		code = CodeAmbiguousID
	default:
		return found[0], nil
	}
	return Frame{}, &SubjectError{Code: code, Subject: id}
}

// names gives each project or each tag once, in the order of Watson.
func (s *snapshot) names(kind string) []string {
	list := []string{}
	for _, f := range s.frames {
		if kind == "tag" {
			list = append(list, f.Tags...)
		} else {
			list = append(list, f.Project)
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}
