// Package client runs trash-put behind typed requests, results, and errors.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// trash-put retries without end when the trash refuses a new record, so each call has a bound.
// A move on one volume is a rename. The home fallback copies, which takes more time per byte.
const (
	moveLimit    = 30 * time.Second
	copyPerSec   = 1_000_000
	recordSuffix = ".trashinfo"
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
	before, folder := stderr[:sepAt], stderr[sepAt+len(sep):]
	const created = "trash-put: .trashinfo created as "
	at := bytes.LastIndex(before, []byte(created))
	if at < 0 {
		return Trashed{}, errors.New("unknown report of trash-put")
	}
	t := Trashed{
		Folder: strings.TrimSuffix(string(folder), "\n"),
		Record: strings.TrimPrefix(string(before[at:]), created),
	}
	name, isRecord := strings.CutSuffix(filepath.Base(t.Record), recordSuffix)
	if !isRecord || name == "" || name == "." || name == ".." || !filepath.IsAbs(t.Folder) ||
		strings.Contains(t.Folder, "\n") || filepath.Dir(t.Record) != filepath.Join(t.Folder, "info") {
		return Trashed{}, errors.New("unknown record of trash-put")
	}
	t.Path = filepath.Join(t.Folder, "files", name)
	return t, nil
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
	return verifyRecord(record)
}

func verifyRecord(record []byte) error {
	rest, ok := bytes.CutPrefix(record, []byte("[Trash Info]\n"))
	if !ok {
		return errors.New("the record lacks a Trash Info header")
	}
	var hasPath, hasDate bool
	for line := range strings.SplitSeq(string(rest), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if val, ok := strings.CutPrefix(line, "Path="); ok {
			if strings.TrimSpace(val) == "" {
				return errors.New("the record holds an empty path")
			}
			hasPath = true
		}
		if val, ok := strings.CutPrefix(line, "DeletionDate="); ok {
			if strings.TrimSpace(val) == "" {
				return errors.New("the record holds an empty deletion date")
			}
			hasDate = true
		}
	}
	if !hasPath || !hasDate {
		return errors.New("the record is incomplete")
	}
	return nil
}
