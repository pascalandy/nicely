// Package client invokes AtomicParsley and checks its local files.
package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Report    string
	Data      map[string]any
	Messages  []string
	Bytes     int64
	Overwrite bool
	Problem   *contract.Outcome
}

var (
	ErrInvalid    = errors.New("invalid request")
	errUnverified = errors.New("unverified result")
)

func Paths() []string {
	var paths []string
	for _, op := range commands {
		paths = append(paths, "atomicparsley "+op)
	}
	return paths
}

func same(old os.FileInfo, path string) bool {
	now, e := os.Lstat(path)
	if old == nil {
		return errors.Is(e, fs.ErrNotExist)
	}
	return e == nil && os.SameFile(old, now) && old.Mode() == now.Mode() && old.ModTime().Equal(now.ModTime()) && old.Size() == now.Size()
}

// Intake records successful skips. Unknown exits and unverifiable success map to RUNTIME.
func failure(stderr string) error {
	if strings.Contains(stderr, "filename/filepath was too long") || strings.Contains(stderr, "not a valid MPEG-4") {
		return ErrInvalid
	}
	return errUnverified
}

func Run(ctx context.Context, c provider.Call, manifest []byte, force bool) (Result, error) {
	result := Result{Data: map[string]any{}, Messages: []string{}}
	op := strings.TrimPrefix(c.Path, "atomicparsley ")
	input := c.Args[0]
	var old os.FileInfo
	if len(c.Args) > 1 {
		old, _ = os.Lstat(c.Args[1])
	}
	var m movie
	var err error
	if op == "list" {
		if lists[input] == "" {
			return result, issue("kind-error", input)
		}
		input = ""
	} else {
		if platform.CheckRegularInput(input) != nil {
			return result, issue("input-error", input)
		}
		m, err = readMovie(input)
		if len(m.brands) > 0 && m.brands[0] == "qt  " {
			return result, issue("quicktime", "")
		}
		if err != nil {
			if len(m.brands) == 0 && !m.has("ftyp") {
				return result, issue("format", input)
			}
			return result, issue("damaged", input)
		}
		if err = m.supported(op, c); err != nil {
			return result, err
		}
	}
	padding := ""
	if op == "compact" {
		padding = "DEFAULT_PAD=0"
	}
	program := wrap.Program{Name: "atomicparsley", Manifest: manifest, Input: input, Env: map[string]string{"LC_ALL": "C", "AP_PADDING": padding, "PIC_OPTIONS": "", "TZ": "UTC"}}
	run := func(args ...string) (string, error) {
		program.Args = args
		e, problem := wrap.Exec(ctx, c, program)
		if problem != nil {
			result.Problem = problem
			return "", errUnverified
		}
		stderr := string(e.Stderr)
		if op == "ipod" && strings.Contains(stderr+string(e.Stdout), "macroblocks were not in the required range") {
			return "", issue("size", "")
		}
		if e.Exit != 0 {
			return "", failure(stderr)
		}
		stdout := strings.TrimSpace(strings.TrimPrefix(string(bytes.ReplaceAll(e.Stdout, []byte("Bokm\x8cl"), []byte("Bokmål"))), "\ufeff"))
		for line := range strings.SplitSeq(stderr+"\n"+stdout, "\n") {
			s := strings.ToLower(line)
			if strings.Contains(s, "warning") || strings.Contains(s, "skipping") {
				result.Messages = append(result.Messages, strings.TrimSpace(line))
			}
		}
		return stdout, nil
	}
	if len(c.Args) == 1 {
		err = result.inspect(op, c.Args[0], m, run)
		return result, err
	}
	dest := c.Args[1]
	if platform.CheckDistinctPaths(input, dest) != nil {
		return result, issue("same", dest)
	}
	plan, err := prepare(c, op, m)
	if err != nil {
		return result, err
	}
	if _, problem := wrap.Check(ctx, c, program); problem != nil {
		result.Problem = problem
		return result, errUnverified
	}
	out := platform.FileOutput{Path: dest, Replace: force}
	if !same(old, dest) {
		return result, platform.ErrOutputChanged
	}
	if err = out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return result, fs.ErrExist
		}
		return result, issue("destination", dest)
	}
	result.Overwrite = old != nil
	if c.Flags["dry-run"] == "true" {
		return result, nil
	}
	var digest [32]byte
	produce := func(stage string) error {
		if !same(old, dest) {
			return platform.ErrOutputChanged
		}
		if plan.file != nil {
			digest = sha256.Sum256(plan.file)
			return os.WriteFile(stage, plan.file, 0o600)
		}
		source := input
		if len(plan.mask) > 0 {
			source = stage + ".input.mp4"
			if e := plan.maskFrames(input, source, m); e != nil {
				return e
			}
		}
		args := append([]string{platform.FileArg(source)}, plan.args...)
		if _, e := run(append(args, "--output", platform.FileArg(stage))...); e != nil {
			return e
		}
		after, e := plan.readOutput(stage, op, c.Flags["name"])
		if e != nil {
			return errUnverified
		}
		if e = plan.verify(c, op, m, after); e != nil {
			return e
		}
		result.Data["media_sha256"] = after.media[0]
		fingerprint := after.fingerprint()
		result.Data["metadata_sha256"] = fingerprint
		result.Data["metadata_checksum"], _ = strconv.ParseUint(fingerprint[:12], 16, 48)
		f, e := os.Open(stage)
		if e != nil {
			return e
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		if _, e = io.Copy(h, f); e != nil {
			return e
		}
		copy(digest[:], h.Sum(nil))
		return nil
	}
	verify := func(r io.Reader) error {
		h := sha256.New()
		if _, e := io.Copy(h, r); e != nil {
			return e
		}
		if !bytes.Equal(h.Sum(nil), digest[:]) {
			return errUnverified
		}
		return nil
	}
	result.Bytes, err = out.Publish(produce, verify)
	if errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	return result, err
}

func (plan *edit) readOutput(stage, op, name string) (movie, error) {
	after, e := readMovie(stage)
	if e != nil {
		return movie{}, errUnverified
	}
	switch {
	case op == "embed":
		e = plan.restoreAttachment(stage, uuid+name, after)
	case plan.temporaryDomain != "":
		e = plan.restoreDomain(stage, after)
	case len(plan.replacements) > 0:
		e = plan.encodeFrames(stage, after)
	default:
		return after, nil
	}
	if e != nil {
		return movie{}, e
	}
	return readMovie(stage)
}
