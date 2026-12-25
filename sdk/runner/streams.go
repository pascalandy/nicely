package runner

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// errTerminalStdin is the error of Run for a program without the terminal
// whose stdin is a terminal.
var errTerminalStdin = errors.New("runner: a program without the terminal cannot read it on stdin")

// feed connects r to what the program reads: a file as it is, and
// otherwise a pipe, and returns the function that starts filling that pipe
// from r once the program has started. Run never waits for that copy,
// because a Read from r may block until its owner closes r, as the
// documentation of exec.Cmd warns of its own copy. Wait closes the pipe
// once the program exits. A terminal fails a program without the terminal.
func feed(cmd *exec.Cmd, r io.Reader, terminal bool) (func(), error) {
	if f, isFile := r.(*os.File); isFile || r == nil {
		if isFile && !terminal && isTerminal(f) {
			return nil, errTerminalStdin
		}
		cmd.Stdin = r
		return func() {}, nil
	}
	w, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	return func() {
		go func() {
			_, _ = io.Copy(w, r)
			_ = w.Close()
		}()
	}, nil
}

// stream copies what a program writes on a pipe that the runner owns, so
// that the runner, not a descendant that holds the pipe, decides when the
// copy ends.
type stream struct {
	to   io.Writer
	r, w *os.File
	done chan struct{}
	// terminal marks a copy to a terminal, which can wait on the terminal
	// itself, such as a full one that nobody reads.
	terminal bool
}

// attach returns what the program writes to: a file as it is, so that the
// program sees a terminal when it is one, and otherwise the write end of a
// pipe whose copy to w the runner controls. A writer that wraps a file, such
// as the stdout of an SDK handler, passes its file. A terminal reaches a
// program without the terminal through a pipe too. Two streams to the same
// writer share one pipe, as exec.Cmd does, so their writes never overlap.
// io.Discard gets the null device, as nil does, so no descendant can hold a
// pipe that nobody reads (3e6a4eff).
func attach(w io.Writer, terminal bool, streams *[]*stream) (io.Writer, error) {
	if w == io.Discard {
		return nil, nil
	}
	if wrapper, wraps := w.(interface{ File() *os.File }); wraps {
		w = wrapper.File()
	}
	if f, isFile := w.(*os.File); w == nil || isFile && (terminal || !isTerminal(f)) {
		return w, nil
	}
	for _, s := range *streams {
		if sameWriter(s.to, w) {
			return s.w, nil
		}
	}
	r, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	// A file reaches this pipe only when it is a terminal.
	_, toTerminal := w.(*os.File)
	s := &stream{to: w, r: r, w: pw, done: make(chan struct{}), terminal: toTerminal}
	go func() {
		_, _ = io.Copy(w, r)
		close(s.done)
	}()
	*streams = append(*streams, s)
	return pw, nil
}

// closeInheritedTerminals marks close-on-exec each descriptor of a terminal
// above stderr, so no program inherits one that the caller of ncly left
// open. Go opens its own files close-on-exec, so only an inherited one stays
// open across exec. Other inherited descriptors, such as a pipe, pass on.
func closeInheritedTerminals() {
	entries, err := os.ReadDir("/dev/fd")
	if err != nil {
		return
	}
	for _, entry := range entries {
		if fd, err := strconv.Atoi(entry.Name()); err == nil && fd > 2 && term.IsTerminal(fd) {
			unix.CloseOnExec(fd)
		}
	}
}

// isTerminal reports whether f is a terminal.
func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

// sameWriter reports whether a and b are the same writer. Comparing two
// values of a type that is not comparable panics, and then they differ.
func sameWriter(a, b io.Writer) (same bool) {
	defer func() { _ = recover() }()
	return a == b
}

// drain lets each copy run until its stream ends or until the deadline
// fires, then stops it. Output written after the deadline is lost. A copy to a
// terminal can wait in a write that closing its pipe never ends, so drain
// leaves it at the deadline. That copy then ends after its write.
func drain(streams []*stream, deadline <-chan time.Time) {
	passed := false
	for _, s := range streams {
		if !passed {
			select {
			case <-s.done:
			case <-deadline:
				passed = true
			}
		}
		_ = s.r.Close()
		if !s.terminal {
			<-s.done
		}
	}
}
