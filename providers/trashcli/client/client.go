// Package client runs trash-put behind typed requests, results, and errors.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// trash-put retries without end when the trash refuses a new record, so each call has a bound.
// A move on one volume is a rename. The home fallback copies, which takes more time per byte.
const (
	moveLimit       = 30 * time.Second
	copyPerSec      = 1_000_000
	recordSuffix    = ".trashinfo"
	trashDateLayout = "2006-01-02T15:04:05"
)

var (
	volumeTrashName = regexp.MustCompile(`^\.Trash-[0-9]+$`)
	uidName         = regexp.MustCompile(`^[0-9]+$`)
)

// Client runs trash-put through sdk/wrap.
type Client struct {
	Manifest []byte
	// Limit replaces moveLimit when it is not zero.
	Limit time.Duration
}

// Request selects the item and how a missing item or trash folder counts.
type Request struct {
	Path          string
	IgnoreMissing bool
	HomeFallback  bool
}

// Trashed names where the item went.
type Trashed struct{ Folder, Path, Record string }

// Prepare checks the program and the item without an effect. A nil target is a missing item
// that the request ignores.
func (c Client) Prepare(ctx context.Context, call provider.Call, req Request) (*Target, error) {
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: "trash-put", Manifest: c.Manifest}); problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	target, err := inspect(req.Path, req.HomeFallback)
	var path *PathError
	if errors.As(err, &path) && path.Code == CodeFileNotFound && req.IgnoreMissing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// A copy of a folder can fail in its middle, after trash-put removed a part of the source.
	if kind := target.Kind(); req.HomeFallback && kind != "file" && kind != "link" {
		return nil, &UsageError{Hint: "home-fallback", Path: req.Path}
	}
	return &target, nil
}

// Put moves the prepared item to the trash, then checks the move.
func (c Client) Put(ctx context.Context, call provider.Call, req Request, target Target) (Trashed, error) {
	data, err := dataHome()
	if err != nil {
		return Trashed{}, &RuntimeError{Err: err}
	}
	program := wrap.Program{
		Name: "trash-put", Args: []string{"-vv", "--", target.Operand}, Manifest: c.Manifest, Input: req.Path,
		Env: map[string]string{
			"LC_ALL": "C", "XDG_DATA_HOME": data, "TRASH_PUT_DISABLE_SHRINK": "1", "TRASH_ENABLE_HOME_FALLBACK": "0",
			"TRASH_PUT_FAKE_UID_FOR_TESTING": strconv.Itoa(os.Getuid()),
		},
		Timeout: c.limit(req, target.Info.Size()),
	}
	if req.HomeFallback {
		program.Args = append([]string{"--home-fallback"}, program.Args...)
		program.Env["TRASH_ENABLE_HOME_FALLBACK"] = "1"
	}
	ended, problem := wrap.Exec(ctx, call, program)
	if problem != nil {
		return Trashed{}, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return Trashed{}, mapFailure(req, target.Operand, ended.Exit, ended.Stderr)
	}
	trashed, err := parseTrashed(target.Operand, ended.Stderr)
	if err == nil {
		err = verify(target, trashed)
	}
	if err != nil {
		return Trashed{}, &RuntimeError{Err: err}
	}
	return trashed, nil
}

// limit gives the home fallback more time for a large file.
func (c Client) limit(req Request, size int64) time.Duration {
	limit := moveLimit
	if c.Limit != 0 {
		limit = c.Limit
	}
	if req.HomeFallback {
		limit += time.Duration(size/copyPerSec) * time.Second
	}
	return limit
}

// parseTrashed reads the last two messages of -vv. A name can hold a line break, so the
// known operand and folder delimit each value.
func parseTrashed(operand string, stderr []byte) (Trashed, error) {
	sep := []byte(".\ntrash-put: '" + operand + "' trashed in ")
	sepAt := bytes.LastIndex(stderr, sep)
	if sepAt < 0 {
		return Trashed{}, errors.New("unknown report of trash-put")
	}
	before := stderr[:sepAt]
	folder := strings.TrimSuffix(string(stderr[sepAt+len(sep):]), "\n")
	if !filepath.IsAbs(folder) || strings.Contains(folder, "\n") {
		return Trashed{}, errors.New("unknown record of trash-put")
	}
	infoDir := filepath.Join(folder, "info")
	marker := []byte("trash-put: .trashinfo created as " + infoDir + string(os.PathSeparator))
	at := lastLinePrefix(before, marker)
	if at < 0 {
		return Trashed{}, errors.New("unknown report of trash-put")
	}
	base := string(before[at+len(marker):])
	if strings.Contains(base, "/") || strings.Contains(base, string(os.PathSeparator)) {
		return Trashed{}, errors.New("unknown record of trash-put")
	}
	name, isRecord := strings.CutSuffix(base, recordSuffix)
	if !isRecord || name == "" || name == "." || name == ".." {
		return Trashed{}, errors.New("unknown record of trash-put")
	}
	return Trashed{
		Folder: folder,
		Path:   filepath.Join(folder, "files", name),
		Record: filepath.Join(infoDir, base),
	}, nil
}

// lastLinePrefix finds the last anchored occurrence of prefix in data.
func lastLinePrefix(data, prefix []byte) int {
	for end := len(data); ; {
		at := bytes.LastIndex(data[:end], prefix)
		if at < 0 {
			return -1
		}
		if at == 0 || data[at-1] == '\n' {
			return at
		}
		end = at + len(prefix) - 1
	}
}

// verify compares the source, the trashed item, and its record with the report.
func verify(target Target, t Trashed) error {
	if now, err := os.Lstat(target.Operand); err == nil && os.SameFile(now, target.Info) {
		return errors.New("the item is still in its place")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	moved, err := os.Lstat(t.Path)
	if err != nil {
		return err
	}
	if moved.Mode().Type() != target.Info.Mode().Type() || moved.Mode().IsRegular() && moved.Size() != target.Info.Size() {
		return fmt.Errorf("the trashed item differs from the source")
	}
	record, err := os.ReadFile(t.Record)
	if err != nil {
		return err
	}
	return verifyRecord(target.Operand, t.Folder, record)
}

// verifyRecord checks the Trash Info header, decoded path, and deletion date.
func verifyRecord(operand, folder string, record []byte) error {
	rest, ok := bytes.CutPrefix(record, []byte("[Trash Info]\n"))
	if !ok {
		return errors.New("the record lacks a Trash Info header")
	}
	body := strings.TrimSuffix(string(rest), "\n")
	var hasPath, hasDate bool
	for line := range strings.SplitSeq(body, "\n") {
		switch {
		case strings.HasPrefix(line, "Path="):
			if hasPath {
				return errors.New("the record repeats Path")
			}
			if err := verifyRecordPath(operand, folder, strings.TrimPrefix(line, "Path=")); err != nil {
				return err
			}
			hasPath = true
		case strings.HasPrefix(line, "DeletionDate="):
			if hasDate {
				return errors.New("the record repeats DeletionDate")
			}
			val := strings.TrimPrefix(line, "DeletionDate=")
			if len(val) != len(trashDateLayout) {
				return errors.New("the record holds an invalid deletion date")
			}
			if _, err := time.Parse(trashDateLayout, val); err != nil {
				return errors.New("the record holds an invalid deletion date")
			}
			hasDate = true
		default:
			return errors.New("the record holds an unexpected line")
		}
	}
	if !hasPath || !hasDate {
		return errors.New("the record is incomplete")
	}
	return nil
}

func verifyRecordPath(operand, folder, raw string) error {
	if raw == "" {
		return errors.New("the record holds an empty path")
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil || decoded == "" {
		return errors.New("the record holds an invalid path")
	}
	if filepath.IsAbs(decoded) {
		if decoded != operand {
			return errors.New("the record path does not match the source")
		}
		return nil
	}
	for seg := range strings.SplitSeq(decoded, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("the record holds an invalid relative path")
		}
	}
	top, ok := volumeTop(folder)
	if !ok {
		return errors.New("a relative record path requires a volume trash")
	}
	if filepath.Join(top, decoded) == operand {
		return nil
	}
	if realTop, err := filepath.EvalSymlinks(top); err == nil && filepath.Join(realTop, decoded) == operand {
		return nil
	}
	return errors.New("the record path does not match the source")
}

// volumeTop returns the volume root when folder is a volume trash directory.
func volumeTop(folder string) (string, bool) {
	base := filepath.Base(folder)
	parent := filepath.Dir(folder)
	if volumeTrashName.MatchString(base) {
		return parent, true
	}
	if uidName.MatchString(base) && filepath.Base(parent) == ".Trash" {
		return filepath.Dir(parent), true
	}
	return "", false
}
