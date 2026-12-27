// Package client checks local ZIP jobs and invokes Info-ZIP.
package client

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInvalidInput = errors.New("invalid ZIP input")
	ErrOccupied     = errors.New("occupied destination")
)

type Job struct {
	Op, Archive, Output, Item string
	Names                     []string
	Replace                   bool
	Manifest                  []byte
	members                   map[string]*zip.File
	addsUTF8                  bool
	appleZipInfo              bool
}

func (j Job) program(name string, args ...string) wrap.Program {
	return wrap.Program{Name: name, Manifest: j.Manifest, Args: args, Timeout: 2 * time.Minute, Env: map[string]string{"LC_ALL": "C", "ZIP": "", "ZIPOPT": "", "UNZIP": "", "UNZIPOPT": "", "ZIPINFO": "", "ZIPINFOOPT": ""}}
}

// UnZip 6 escapes flagged names under LC_ALL=C. Read the literal UTF-8
// bytes already checked by names. ZipInfo mode requires -Z first.
func (j Job) unzip(flag string, args ...string) wrap.Program {
	// Apple's ZipInfo rejects -UU and replaces nonprintable bytes with '?'.
	// Darwin's single-byte PT154 locale treats every UTF-8 high byte as
	// printable. Read still requires an exact match, even if the locale is absent.
	if j.appleZipInfo && flag == "-Z1" {
		p := j.program("unzip", append([]string{flag}, args...)...)
		p.Env["LC_ALL"] = "kk_KZ.PT154"
		return p
	}
	options := []string{flag}
	if j.hasUTF8Names() {
		options = append(options, "-UU")
	}
	return j.program("unzip", append(options, args...)...)
}

func literal(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsAny(s, "*?[]\\\r\n\x00") && !strings.HasPrefix(s, "-") && fs.ValidPath(s) && s != "."
}

func names(files []*zip.File) ([]string, error) {
	var result []string
	seen := map[string]bool{}
	for _, f := range files {
		n := strings.TrimSuffix(f.Name, "/")
		if !literal(n) || seen[n] || f.Flags&1 != 0 || (!f.Mode().IsRegular() && !f.Mode().IsDir()) {
			return nil, ErrInvalidInput
		}
		seen[n] = true
		result = append(result, f.Name)
	}
	return result, nil
}

func (j *Job) Prepare(ctx context.Context, c provider.Call) (*contract.Outcome, error) {
	bins := []string{"unzip"}
	if j.Op == "check" {
		bins = []string{"zip", "unzip"}
	} else if j.Output != "" && j.Op != "extract" {
		bins = []string{"zip"}
	}
	for _, b := range bins {
		found, bad := wrap.Check(ctx, c, j.program(b))
		if bad != nil {
			return bad, nil
		}
		j.appleZipInfo = j.Op == "list" && runtime.GOOS == "darwin" && found.Path == "/usr/bin/unzip"
	}
	if j.Archive != "" {
		if platform.CheckRegularInput(j.Archive) != nil || strings.ContainsAny(j.Archive, "*?[]\\") {
			return nil, ErrInvalidInput
		}
		z, e := zip.OpenReader(j.Archive)
		if e != nil {
			return nil, ErrInvalidInput
		}
		defer func() { _ = z.Close() }()
		j.Names, e = names(z.File)
		if e != nil || len(j.Names) == 0 || (j.Op == "remove" && len(j.Names) == 1) || validate(j.Archive, z) != nil {
			return nil, ErrInvalidInput
		}
		j.members = make(map[string]*zip.File, len(z.File))
		for _, f := range z.File {
			j.members[f.Name] = f
		}
		if j.Op == "entry" || j.Op == "remove" {
			f := j.members[j.Item]
			if f == nil || !f.Mode().IsRegular() || (j.Op == "entry" && f.UncompressedSize64 > 1_000_000) {
				return nil, ErrInvalidInput
			}
		}
	}
	if j.Output == "" {
		return nil, nil
	}
	if j.Op == "extract" {
		if _, e := os.Lstat(j.Output); e == nil {
			return nil, ErrOccupied
		}
		if filepath.Clean(j.Output) != j.Output {
			return nil, ErrInvalidInput
		}
		parent, e := os.Stat(filepath.Dir(j.Output))
		if e != nil || !parent.IsDir() {
			return nil, ErrInvalidInput
		}
		return nil, nil
	}
	if !strings.HasSuffix(j.Output, ".zip") || j.Archive != "" && platform.CheckDistinctPaths(j.Archive, j.Output) != nil {
		return nil, ErrInvalidInput
	}
	if j.Op != "remove" {
		if !literal(j.Item) {
			return nil, ErrInvalidInput
		}
		out, e := filepath.Abs(j.Output)
		if e != nil {
			return nil, ErrInvalidInput
		}
		root, e := filepath.Abs(j.Item)
		if e != nil || strings.HasPrefix(out, root+string(os.PathSeparator)) {
			return nil, ErrInvalidInput
		}
		e = filepath.WalkDir(j.Item, func(path string, d fs.DirEntry, e error) error {
			if e != nil || !literal(path) || d.Type()&os.ModeSymlink != 0 {
				return ErrInvalidInput
			}
			if j.Op == "change" && len(path) != utf8.RuneCountInString(path) {
				j.addsUTF8 = true
			}
			if d.IsDir() {
				return nil
			}
			if platform.CheckRegularInput(path) != nil || platform.CheckDistinctPaths(path, j.Output) != nil {
				return ErrInvalidInput
			}
			return nil
		})
		if e != nil {
			return nil, ErrInvalidInput
		}
	}
	_, e := os.Lstat(j.Output)
	j.Replace = e == nil
	if (platform.FileOutput{Path: j.Output, Replace: j.Replace}).Check() != nil {
		return nil, ErrInvalidInput
	}
	return nil, nil
}

func (j Job) Read(ctx context.Context, c provider.Call) ([]byte, *contract.Outcome, error) {
	flag := map[string]string{"list": "-Z1", "entry": "-p", "test": "-tqq", "check": "-T"}[j.Op]
	p := j.unzip(flag, platform.FileArg(j.Archive))
	if j.Op == "entry" {
		p.Args = append(p.Args, j.Item)
	}
	if j.Op == "check" {
		// Zip invokes a shell for -T. Give it only a private, fixed basename.
		dir, e := os.MkdirTemp("", "ncly-zip-")
		if e != nil {
			return nil, nil, e
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := filepath.Join(dir, "input.zip")
		if e = copyArchive(j.Archive, path); e != nil {
			return nil, nil, e
		}
		p = j.program("zip", "-T", path)
	}
	end, bad := wrap.Exec(ctx, c, p)
	if bad != nil {
		return nil, bad, nil
	}
	if end.Exit != 0 {
		fail := end.Failed()
		return nil, &fail, nil
	}
	if j.Op == "entry" {
		f := j.members[j.Item]
		if uint64(len(end.Stdout)) != f.UncompressedSize64 || crc32.ChecksumIEEE(end.Stdout) != f.CRC32 {
			return nil, nil, fs.ErrInvalid
		}
	}
	if j.Op == "list" && string(end.Stdout) != strings.Join(j.Names, "\n")+"\n" {
		return nil, nil, fs.ErrInvalid
	}
	if j.Op == "check" && !strings.HasSuffix(strings.TrimSpace(string(end.Stdout)), " OK") {
		return nil, nil, fs.ErrInvalid
	}
	return end.Stdout, nil, nil
}

func (j Job) Write(ctx context.Context, c provider.Call) (int, *contract.Outcome, error) {
	var problem *contract.Outcome
	count := 0
	var digest []byte
	verify := func(r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if !bytes.Equal(digest, h.Sum(nil)) {
			return fs.ErrInvalid
		}
		return nil
	}
	produce := func(stage string) error {
		utf8Names := j.addsUTF8 || j.hasUTF8Names()
		args := []string{"-q", "-r", "-MM", platform.FileArg(stage), j.Item}
		if j.Op == "remove" {
			args = []string{"-q", "-d", platform.FileArg(stage), j.Item}
		}
		if j.Archive != "" {
			if utf8Names {
				// Match literal bytes instead of Info-ZIP's locale-specific escapes.
				args = append([]string{"-UN=N"}, args...)
			}
			if e := copyArchive(j.Archive, stage); e != nil {
				return e
			}
		}
		end, bad := wrap.Exec(ctx, c, j.program("zip", args...))
		if bad != nil {
			problem = bad
			return ErrInvalidInput
		}
		if end.Exit != 0 {
			f := end.Failed()
			problem = &f
			return ErrInvalidInput
		}
		if utf8Names {
			if err := restoreUTF8(stage); err != nil {
				return err
			}
		}
		z, e := zip.OpenReader(stage)
		if e != nil {
			return e
		}
		defer func() { _ = z.Close() }()
		ns, e := names(z.File)
		if e != nil {
			return e
		}
		if e = j.checkContents(z.File); e != nil {
			return e
		}
		if e = validate(stage, z); e != nil {
			return e
		}
		count = len(ns)
		digest, e = fingerprint(stage)
		return e
	}
	_, e := (platform.FileOutput{Path: j.Output, Replace: j.Replace}).Publish(produce, verify)
	if errors.Is(e, fs.ErrExist) || errors.Is(e, platform.ErrOutputChanged) {
		return 0, nil, ErrOccupied
	}
	return count, problem, e
}

func copyArchive(source, dest string) error {
	from, e := os.Open(source)
	if e != nil {
		return e
	}
	defer func() { _ = from.Close() }()
	to, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if e != nil {
		return e
	}
	_, err := io.Copy(to, from)
	return errors.Join(err, to.Close())
}
