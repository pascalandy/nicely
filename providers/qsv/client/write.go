package client

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// writeFile makes one file in the private folder, checks it whole, and publishes it.
func (j *job) writeFile() (Result, error) {
	dest := j.req.Args["out"]
	old, statErr := os.Lstat(dest)
	res := Result{Data: map[string]any{"output": dest}, Overwrite: statErr == nil}
	if j.req.DryRun && j.op.NoTrial {
		return res, nil
	}
	private, err := j.produce()
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(private)
	if err != nil {
		return Result{}, &RuntimeError{Detail: "qsv wrote no result"}
	}
	if info.Size() == 0 {
		return Result{}, &EmptyOutputError{}
	}
	if err := j.restoreNames(private); err != nil {
		return Result{}, err
	}
	found, err := j.measure(private)
	if err == nil {
		err = j.checkCells(private)
	}
	if err != nil {
		return Result{}, err
	}
	for name, value := range found {
		res.Data[name] = value
	}
	if err := j.sameRows(found); err != nil {
		return Result{}, err
	}
	if j.req.DryRun {
		return res, nil
	}
	if changed(old, dest) {
		return Result{}, &OutputConflictError{Path: dest}
	}
	if res.Bytes, err = publish(private, dest, j.req.Force); err != nil {
		return Result{}, err
	}
	res.Data["bytes_written"] = res.Bytes
	return res, nil
}

// changed reports that another writer touched the file that the caller agreed to replace.
func changed(old os.FileInfo, dest string) bool {
	if old == nil {
		return false
	}
	now, err := os.Lstat(dest)
	return err != nil || !os.SameFile(old, now) || !old.ModTime().Equal(now.ModTime()) || old.Size() != now.Size()
}

// produce runs qsv and returns the private file that holds the result.
func (j *job) produce() (string, error) {
	if j.op.Index && j.req.Args["select"] != "" {
		if _, err := j.exec(j.program([]string{"index", "--", j.req.Args["in"]})); err != nil {
			return "", err
		}
	}
	if strings.HasPrefix(j.op.Call, "get ") {
		if err := j.seed(); err != nil {
			return "", err
		}
	}
	if err := j.checkKey(); err != nil {
		return "", err
	}
	if err := j.checkTemplate(); err != nil {
		return "", err
	}
	if err := j.checkSheet(); err != nil {
		return "", err
	}
	if _, err := j.start(); err != nil {
		return "", err
	}
	switch {
	case j.op.Side != "":
		return j.only(filepath.Dir(j.req.Args["in"]), j.op.Side)
	case j.op.names("dir"):
		return j.only(j.ws.path("out"), "")
	}
	return j.result(), nil
}

// start runs the call of the operation. A key and the answers of a language model reach qsv on its standard input.
func (j *job) start(accept ...int) (wrap.Ended, error) {
	args := j.argv()
	program := j.program(args)
	stdin, err := j.responses()
	if err != nil {
		return wrap.Ended{}, err
	}
	if key := j.req.Flags["key-file"]; key != "" {
		stdin = key
		program.Args = append([]string{args[0], "--keyed"}, args[1:]...)
	}
	if !j.op.Kind.reads() && !j.op.Kind.cache() {
		// Some calls write their result on stdout even with an output file.
		if j.toStdout() {
			f, err := os.OpenFile(j.result(), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
			if err != nil {
				return wrap.Ended{}, &RuntimeError{Detail: err.Error()}
			}
			program.Stdout = f
			end, err := j.feed(program, stdin, accept...)
			if closeErr := f.Close(); err == nil && closeErr != nil {
				err = &RuntimeError{Detail: closeErr.Error()}
			}
			return end, err
		}
		program.DiscardStdout = true
	}
	return j.feed(program, stdin, accept...)
}

// toStdout reports a call without the option --output.
func (j *job) toStdout() bool {
	return slices.Contains([]string{"foreach", "schema", "describegpt"}, strings.Fields(j.op.Call)[0]) && j.op.Side == ""
}

// only returns the single file of dir whose name ends with suffix.
func (j *job) only(dir, suffix string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", &RuntimeError{Detail: err.Error()}
	}
	var found []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), suffix) {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	if len(found) != 1 {
		return "", &RuntimeError{Detail: "qsv did not write one result file"}
	}
	return found[0], nil
}

// publish copies the checked private file to its destination. The published bytes must equal the checked ones.
func publish(private, dest string, replace bool) (int64, error) {
	want, err := fileSum(private)
	if err != nil {
		return 0, &RuntimeError{Detail: err.Error()}
	}
	size, err := platform.FileOutput{Path: dest, Replace: replace}.Publish(func(stage string) error {
		return copyFile(private, stage)
	}, func(r io.Reader) error {
		sum := sha256.New()
		if _, err := io.Copy(sum, r); err != nil {
			return err
		}
		if !bytes.Equal(sum.Sum(nil), want) {
			return &RuntimeError{Detail: "the published copy differs"}
		}
		return nil
	})
	return size, outputError(dest, err)
}

func fileSum(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	_, err = io.Copy(sum, f)
	return sum.Sum(nil), err
}
