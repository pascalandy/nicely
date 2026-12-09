package cases

import (
	"bytes"
	"io"
	"os"
	"os/exec"
)

// File is not os.File, so a pointer to it gets no exemption.
type File struct{ bytes.Buffer }

// sameNamedFile shares a *File that is not an *os.File.
func sameNamedFile(name string, log *File) error {
	cmd := exec.Command(name)
	cmd.Stdout, cmd.Stderr = io.MultiWriter(os.Stdout, log), io.MultiWriter(os.Stderr, log) // want `Stdout and Stderr reach log through two writers`
	return cmd.Run()
}

// MultiWriter is not io.MultiWriter, so the rule reads no destination in it.
func MultiWriter(writers ...io.Writer) io.Writer { return writers[0] }

// localMultiWriter calls a function that only shares the name of io.MultiWriter.
func localMultiWriter(name string) error {
	var b bytes.Buffer
	cmd := exec.Command(name)
	cmd.Stdout, cmd.Stderr = MultiWriter(&b), MultiWriter(&b)
	return cmd.Run()
}

// mux has a method that only shares the name of io.MultiWriter.
type mux struct{}

func (mux) MultiWriter(writers ...io.Writer) io.Writer { return writers[0] }

// methodMultiWriter calls that method on both streams.
func methodMultiWriter(name string) error {
	var b bytes.Buffer
	var m mux
	cmd := exec.Command(name)
	cmd.Stdout, cmd.Stderr = m.MultiWriter(&b), m.MultiWriter(&b)
	return cmd.Run()
}

// streams is not a child, although its fields share the names Stdout and Stderr.
type streams struct{ Stdout, Stderr io.Writer }

// notAChild assigns the fields of a value that is no child.
func notAChild() streams {
	var b bytes.Buffer
	var s streams
	s.Stdout, s.Stderr = &b, io.MultiWriter(&b)
	other := []string{"a"}
	count := len(other)
	count = count + 1
	_ = count
	return s
}
