package client

import (
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// maxScript bounds a script, and maxOutputs the images that one script writes.
	maxScript  = 1_000_000
	maxOutputs = 1_000
)

// word is a part of a script: an image to read, an image to write, or text that the provider checked.
type word struct {
	text        string
	read, write bool
}

// script holds the words of each line. One gm process runs them all.
type script struct {
	lines [][]word
	files []File
	read  []string
}

func readScript(path string) (string, error) {
	if err := checkInput(path); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", invalid("input", "%s", err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxScript+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxScript || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", &ScriptError{1, "the script is no UTF-8 text of at most 1 MB"}
	}
	return string(data), nil
}

// input adds an image to read. An image that an earlier line writes is no file of the caller.
func (s *script) input(path string) word {
	for _, f := range s.files {
		if f.Path == path {
			return word{text: path, read: true}
		}
	}
	s.read = append(s.read, path)
	return word{text: path, read: true}
}

func (s *script) output(path string, encode []string, line int) (word, error) {
	f, err := target(path, encode)
	if err != nil {
		return word{}, &ScriptError{line, "the output extension names no format of this command"}
	}
	if len(s.files) == maxOutputs {
		return word{}, &ScriptError{line, "the script writes too many images"}
	}
	s.files = append(s.files, f)
	return word{text: path, write: true}, nil
}

// names maps each path of the script to a private name. A line can read what an earlier line wrote.
type names struct {
	s       *session
	loaded  map[string]string
	written map[string]string
	files   []File
	next    int
	// single refuses animations, because an MSL image keeps one frame of them.
	single bool
}

func (n *names) private(w word) (string, error) {
	switch {
	case w.write:
		arg := "MIFF:" + n.files[n.next].ref
		n.next++
		n.written[w.text] = arg
		return arg, nil
	case !w.read:
		return w.text, nil
	}
	if arg := n.written[w.text]; arg != "" {
		return arg, nil
	}
	if arg := n.loaded[w.text]; arg != "" {
		return arg, nil
	}
	p, err := n.s.load(w.text)
	if err != nil {
		return "", err
	}
	if n.single {
		if err := p.single(); err != nil {
			return "", err
		}
	}
	n.loaded[w.text] = p.arg
	return p.arg, nil
}

// job runs the script that render makes from the private words of each line.
func (s script) job(path, verb string, render func([][]string) string) (job, error) {
	if len(s.files) == 0 {
		return job{}, &ScriptError{1, "the script writes no image"}
	}
	return job{read: append(s.read, path), files: s.files, draw: func(session *session, files []File) error {
		n := names{s: session, loaded: map[string]string{}, written: map[string]string{}, files: files, single: verb == "conjure"}
		lines := make([][]string, len(s.lines))
		for i, line := range s.lines {
			for _, w := range line {
				text, err := n.private(w)
				if err != nil {
					return err
				}
				lines[i] = append(lines[i], text)
			}
			if verb == "batch" && lines[i][0] == "montage" {
				first, err := session.unlabeled()
				if err != nil {
					return err
				}
				lines[i] = slices.Insert(lines[i], 1, first...)
			}
		}
		private := session.path("")
		if err := os.WriteFile(private, []byte(render(lines)), 0o600); err != nil {
			return err
		}
		args := []string{verb}
		if verb == "batch" {
			args = append(args, "-stop-on-error", "on", "-escape", "unix", private)
		} else {
			args = append(args, private)
		}
		_, err := session.gm(args...)
		return err
	}}, nil
}
