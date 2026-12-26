package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// lockWait is how long a write waits for another write of Nicely on the same folder.
const lockWait = 10 * time.Second

// Write says where and how to run a change.
type Write struct {
	Data       string
	Dry, Force bool
}

// Changed is what a planned or completed change gives.
type Changed struct {
	Folder  string
	Created bool
	// Wrote says that the change differs from what the folder held.
	Wrote bool
	// Replaces says that the change replaces a file that exists.
	Replaces bool
	// Frame is the frame that the call added or removed.
	Frame *Frame
	// Timer runs after the call.
	Timer *Timer
	// Dropped is the timer that cancel ended.
	Dropped *Timer
	// Frames counts all frames after the call, and Touched those that it added or changed.
	Frames, Touched int
}

// utcZone keeps each time exact, because the files of Watson hold seconds since 1970.
var utcZone = map[string]string{"TZ": "UTC"}

// apply runs work on a private copy, then replaces the changed files. work checks the change itself.
func (c Client) apply(ctx context.Context, call provider.Call, w Write, creates bool, work func(*session, *Changed) error) (Changed, error) {
	c, err := c.checked(ctx, call)
	if err != nil {
		return Changed{}, err
	}
	folder, err := Folder(w.Data)
	if err != nil {
		return Changed{}, err
	}
	if !w.Dry {
		free, err := hold(ctx, folder)
		if err != nil {
			return Changed{}, err
		}
		defer free()
	}
	before, err := load(folder, w.Data != "" && !creates)
	if err != nil {
		return Changed{}, err
	}
	if !before.exists && (w.Data != "" || os.Getenv("WATSON_DIR") != "") {
		parent := filepath.Dir(strings.TrimRight(folder, "/"))
		if info, err := os.Stat(parent); err != nil || !info.IsDir() {
			return Changed{}, &SubjectError{Code: CodeFolderNotFound, Subject: parent}
		}
	}
	s, err := c.session(before, w.Force)
	if err != nil {
		return Changed{}, err
	}
	defer s.close()
	result := Changed{Folder: folder, Created: !before.exists}
	if err := work(s, &result); err != nil {
		return Changed{}, err
	}
	after, err := s.after()
	if err != nil {
		return Changed{}, err
	}
	result.Frames, result.Timer = len(after.frames), after.timer
	// The frames come first. A crash before the state then keeps the time.
	var changed []string
	for _, name := range []string{framesFile, stateFile} {
		if !bytes.Equal(before.raw[name], after.raw[name]) {
			changed = append(changed, name)
			result.Replaces = result.Replaces || before.raw[name] != nil
		}
	}
	result.Wrote = len(changed) > 0
	if w.Dry || !result.Wrote {
		return result, nil
	}
	return result, save(before, after, changed)
}

func (s *session) after() (*snapshot, error) {
	after, err := load(s.data(), true)
	if err != nil {
		return nil, errShape
	}
	return after, nil
}

// hold lets one write of Nicely at a time work on a folder. The lock lives in the state folder of Nicely.
func hold(ctx context.Context, folder string) (func(), error) {
	full, err := filepath.Abs(folder)
	if err != nil {
		return nil, &RuntimeError{Err: err}
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		full = real
	}
	home, _ := os.UserHomeDir()
	state := config.Locate(home, os.LookupEnv).State
	if state == "" {
		return nil, &RuntimeError{Err: errors.New("no state folder")}
	}
	sum := sha256.Sum256([]byte(full))
	free, err := platform.Lock(ctx, filepath.Join(state, "watson", hex.EncodeToString(sum[:8])+".lock"), lockWait)
	switch {
	case ctx.Err() != nil:
		return nil, stopped(ctx)
	case errors.Is(err, platform.ErrLocked):
		return nil, &SubjectError{Code: contract.Temporary, Subject: folder}
	case err != nil:
		return nil, &RuntimeError{Err: err}
	}
	return free, nil
}
