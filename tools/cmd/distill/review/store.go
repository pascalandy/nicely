package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/tools/cmd/distill/state"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func head(repo string) (string, error) {
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"--no-optional-locks", "--no-replace-objects", "-c", "core.fsmonitor=false", "-C", repo}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1"}
		out, err := cmd.Output()
		return strings.TrimSuffix(string(out), "\n"), err
	}
	top, err := git("rev-parse", "--show-toplevel", "HEAD")
	dir, rev, _ := strings.Cut(top, "\n")
	if err != nil || dir != repo || !revision.MatchString(rev) {
		return "", fmt.Errorf("review requires a local Git checkout and commit")
	}
	// Assume-unchanged and skip-worktree can hide tracked edits from status.
	tracked, err := git("ls-files", "-v", "-z")
	if err != nil || tracked == "" {
		return "", fmt.Errorf("cannot verify tracked files in the checkout")
	}
	for name := range strings.SplitSeq(tracked, "\x00") {
		if name != "" && !strings.HasPrefix(name, "H ") {
			return "", fmt.Errorf("restore normal tracking before review")
		}
	}
	dirty, err := git("status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil || dirty != "" {
		return "", fmt.Errorf("dirty or unverifiable checkout. Commit all edits before review")
	}
	return rev, nil
}

var errIncomplete = errors.New("incomplete review history. Restore the latest verified review.head and review.jsonl together or stop this attempt")

func saved(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errIncomplete
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, errIncomplete
	}
	return data, nil
}

func writeRecord(dir *os.File, path string, mode int, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|mode|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return errors.Join(errIncomplete, err)
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Sync(), file.Close(), dir.Sync()); err != nil {
		return errors.Join(errIncomplete, err)
	}
	return nil
}

// Check validates history without writing when event is nil. Only an empty diagnostic with no error permits approval.
func Check(w *workspace.Workspace, b Binding, event *Event) (Result, error) {
	if _, err := workspace.Open(w.Dir(), b.Attempt); err != nil {
		return Result{}, err
	}
	dir, err := os.Open(w.Dir())
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = dir.Close() }()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return Result{}, err
	}
	owner, err := os.ReadFile(filepath.Join(w.Dir(), ".owner.json"))
	if err != nil {
		return Result{}, err
	}
	path := filepath.Join(w.Dir(), "review.jsonl")
	checkpoint := filepath.Join(w.Dir(), "review.head")
	data, err := saved(path)
	if err != nil {
		return Result{}, err
	}
	pin, err := saved(checkpoint)
	if err != nil {
		return Result{}, err
	}
	h := history{seen: map[string]bool{}, Result: Result{Diagnostic: "Missing review. Obtain independent approval"}}
	// The separate head binds every byte of history, including its final newline, to this workspace.
	digest := func(log []byte) []byte {
		return fmt.Appendf(nil, "%x\n", sha256.Sum256(append(owner, log...)))
	}
	if (data != nil || pin != nil) && !bytes.Equal(pin, digest(data)) {
		return Result{}, errIncomplete
	}
	for rest := data; len(rest) > 0; {
		line, tail, ok := bytes.Cut(rest, []byte("\n"))
		var e Event
		if !ok || json.Unmarshal(line, &e) != nil {
			return Result{}, errIncomplete
		}
		if err := h.apply(b, e); err != nil {
			return Result{}, err
		}
		rest = tail
	}
	h.Revision, err = head(b.Repository)
	if err != nil {
		return Result{}, err
	}
	if event != nil {
		if event.Revision != h.Revision {
			return Result{}, fmt.Errorf("stale review. Supply the current full commit ID")
		}
		if err := h.apply(b, *event); err != nil {
			return Result{}, err
		}
		// Persist the new head first. An interruption leaves a mismatch that blocks replay and further writes.
		raw, err := json.Marshal(event)
		if err != nil {
			return Result{}, err
		}
		raw = append(raw, '\n')
		if err := writeRecord(dir, checkpoint, os.O_TRUNC, digest(append(data, raw...))); err != nil {
			return Result{}, err
		}
		if err := writeRecord(dir, path, os.O_APPEND, raw); err != nil {
			return Result{}, err
		}
	}
	if h.Rounds > 0 && h.last.Revision != h.Revision {
		h.Diagnostic = "stale review. Obtain approval for the current revision"
	}
	if h.Diagnostic == "" {
		h.ApprovedRevision = h.Revision
	} else if !state.CanReview(h.Rounds, h.Rounds+1) {
		h.Diagnostic += ". Review budget exhausted, stop"
	}
	return h.Result, nil
}
