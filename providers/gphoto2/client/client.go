// Package client runs gphoto2 against an explicit Directory Browse camera.
package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request describes a validated command and its local execution policy.
type Request struct {
	Operation  string
	Args       []string
	Force, Dry bool
	Manifest   []byte
}

// Result carries the report or a planned write destination.
type Result struct {
	Report, Target string
	Count          int
	Problem        *contract.Outcome
}

type session struct {
	ctx     context.Context
	call    provider.Call
	program wrap.Program
	root    string
	result  Result
}

var (
	ErrInvalid  = errors.New("invalid camera argument")
	ErrOccupied = errors.New("occupied camera entry")
	ErrConfirm  = errors.New("deletion needs confirmation")
	errFailed   = errors.New("camera command failed")
)

// Run probes the program even for a dry run.
func Run(ctx context.Context, call provider.Call, r Request) (Result, error) {
	s := session{ctx: ctx, call: call, program: wrap.Program{Name: "gphoto2", Manifest: r.Manifest, Env: map[string]string{"LC_ALL": "C"}, OutputLimit: 4 << 20}}
	if _, problem := wrap.Check(ctx, call, s.program); problem != nil {
		return Result{Problem: problem}, errFailed
	}
	if len(r.Args) > 0 {
		root, err := filepath.EvalSymlinks(r.Args[0])
		if err != nil {
			return Result{}, ErrInvalid
		}
		root, err = filepath.Abs(root)
		if err != nil || !directory(root) {
			return Result{}, ErrInvalid
		}
		s.root = root
		s.program.Args = []string{"--camera", "Directory Browse", "--port", "disk:" + root, "--no-recurse"}
	}
	err := s.run(r)
	return s.result, err
}

func directory(path string) bool { info, err := os.Stat(path); return err == nil && info.IsDir() }

func (s *session) exec(stage string, args ...string) (string, error) {
	p := s.program
	p.Args = append(p.Args, args...)
	var end wrap.Ended
	var err error
	if stage == "" {
		end, s.result.Problem = wrap.Exec(s.ctx, s.call, p)
	} else {
		end, s.result.Problem, err = wrap.StreamFile(s.ctx, s.call, p, stage)
	}
	if s.result.Problem != nil || err != nil {
		return "", errFailed
	}
	if end.Exit != 0 {
		// sources/trial.txt, --get-file with an unavailable number.
		if strings.Contains(string(end.Stderr), "Bad file number.") {
			return "", ErrInvalid
		}
		return "", errFailed
	}
	return strings.TrimRight(string(end.Stdout), "\r\n"), nil
}

func (s *session) run(r Request) error {
	switch r.Operation {
	case "list-files", "get-file", "delete-file", "get-all-files", "show-info":
		return s.files(r)
	case "upload-file", "mkdir", "rmdir":
		return s.change(r)
	}
	report, err := s.exec("", "--"+r.Operation)
	if err != nil {
		return err
	}
	lines := strings.Split(report, "\n")
	n := 0
	switch r.Operation {
	case "auto-detect":
		if len(lines) < 2 || !strings.HasPrefix(report, "Model ") || !strings.Contains(lines[0], "Port") || !strings.HasPrefix(lines[1], "---") {
			return errFailed
		}
		n = len(lines) - 2
	case "list-ports", "list-cameras":
		prefix, headers := "Devices found: ", 3
		if r.Operation == "list-cameras" {
			prefix, headers = "Number of supported cameras: ", 2
		}
		n, err = strconv.Atoi(strings.TrimPrefix(lines[0], prefix))
		if err != nil || !strings.HasPrefix(report, prefix) || n < 0 || len(lines) != n+headers {
			return errFailed
		}
	case "num-files":
		const prefix = "Number of files in folder '/': "
		n, err = strconv.Atoi(strings.TrimPrefix(report, prefix))
		if err != nil || !strings.HasPrefix(report, prefix) || n < 0 {
			return errFailed
		}
	case "list-folders":
		if !strings.Contains(lines[0], "folder '/'") {
			return errFailed
		}
		for _, line := range lines[1:] {
			if !strings.HasPrefix(line, " - ") {
				return errFailed
			}
			n++
		}
	default:
		return ErrInvalid
	}
	s.result.Report, s.result.Count = report, n
	return nil
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\r\n\x00")
}

func (s *session) files(r Request) error {
	raw, err := s.exec("", "--quiet", "--list-files")
	if err != nil {
		return err
	}
	var names []string
	var report strings.Builder
	if raw != "" {
		for i, line := range strings.Split(raw, "\n") {
			name, ok := strings.CutPrefix(line, "//")
			if !ok || !validName(name) {
				return errFailed
			}
			info, e := os.Lstat(filepath.Join(s.root, name))
			if e != nil || !info.Mode().IsRegular() {
				return ErrInvalid
			}
			names = append(names, name)
			fmt.Fprintf(&report, "%d\t%s\n", i+1, name)
		}
	}
	s.result.Count = len(names)
	s.result.Report = strings.TrimSuffix(report.String(), "\n")
	if r.Operation == "list-files" {
		return nil
	}
	if r.Operation == "get-all-files" {
		return s.importFiles(r, names)
	}
	number := r.Args[1]
	i, err := strconv.Atoi(number)
	if err != nil || i < 1 || i > len(names) || strconv.Itoa(i) != number {
		return ErrInvalid
	}
	name := names[i-1]
	src := filepath.Join(s.root, name)
	s.result = Result{Count: 1, Target: src, Report: name}
	switch r.Operation {
	case "show-info":
		text, e := s.exec("", "--show-info", number)
		if e != nil {
			return e
		}
		if !strings.HasPrefix(text, "Information on file '"+name+"'") || !strings.Contains(text, "\nFile:") || !strings.Contains(text, "Size:") {
			return errFailed
		}
		s.result.Report = text
	case "delete-file":
		if !r.Force {
			return ErrConfirm
		}
		if r.Dry {
			return nil
		}
		if _, e := s.exec("", "--delete-file", number); e != nil {
			return e
		}
		return removed(src)
	case "get-file":
		return s.download(r, number, src)
	}
	return nil
}
