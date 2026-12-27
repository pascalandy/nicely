// Package client isolates upstream files and publishes verified results.
package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result counts chapter marks, parts or published files.
type Result struct {
	Text     string
	Count    int
	Dry      bool
	Folder   bool
	Metadata map[string]string
	SecondMS int
}
type request struct {
	ctx      context.Context
	call     provider.Call
	manifest []byte
	job      string
	dir      string
	duration float64
	lines    []string
}

func (r request) fail(code contract.Code, key string) *contract.Outcome {
	out := provider.Fail(r.call, code, "m4btool."+key, "m4btool."+key, nil)
	return &out
}
func (r request) failed() *contract.Outcome   { return r.fail(contract.Runtime, "runtime") }
func (r request) invalid() *contract.Outcome  { return r.fail(contract.UsageInvalid, "invalid") }
func (r request) occupied() *contract.Outcome { return r.fail("M4BTOOL_OCCUPIED", "occupied") }

func (r request) program(name string) wrap.Program {
	return wrap.Program{Name: name, Manifest: r.manifest, Timeout: 90 * time.Second, Env: map[string]string{"LC_ALL": "C", "M4B_TOOL_PLUGINS": ""}}
}

func (r request) exec(name string, args ...string) (string, *contract.Outcome) {
	p := r.program(name)
	p.Args = args
	e, problem := wrap.Exec(r.ctx, r.call, p)
	if problem != nil {
		return "", problem
	}
	if e.Exit != 0 {
		return "", r.failed()
	}
	return string(e.Stdout), nil
}

func validTags(value string) bool {
	keys := strings.Fields("album albumartist artist chapters comment copyright cover description disk disks encoded-by encoder genre grouping language longdesc lyrics name performer publisher sortalbum sortartist sortname track tracks writer year")
	for key := range strings.SplitSeq(value, ",") {
		if !slices.Contains(keys, key) {
			return false
		}
	}
	return true
}

func (r request) inputs() ([]string, bool) {
	a := r.call.Args
	switch r.job {
	case "meta":
		return a, true
	case "merge", "merge-filenames":
		return a[1:], len(a) > 1
	case "merge-tags":
		return a[3:], len(a) > 4 && a[1] != "" && a[2] != ""
	case "import-chapters":
		return a[1:], true
	case "split":
		return a[1:2], a[2] == "mp3" || a[2] == "m4b"
	case "split-fixed":
		n, err := strconv.ParseUint(a[2], 10, 32)
		return a[1:2], err == nil && n > 0 && n <= 86400
	case "tag":
		return a[1:2], a[2] != "" && a[3] != ""
	case "remove":
		return a[1:2], validTags(a[2])
	default:
		return a[1:2], true
	}
}

// Run checks every dependency and input before creating a staging directory.
func Run(ctx context.Context, c provider.Call, manifest []byte) (Result, *contract.Outcome) {
	r := request{ctx: ctx, call: c, manifest: manifest, job: strings.TrimPrefix(c.Path, "m4btool ")}
	for _, name := range []string{"m4b-tool", "php", "ffmpeg", "mp4art", "mp4chaps", "mp4info", "mp4tags"} {
		if _, problem := wrap.Check(ctx, c, r.program(name)); problem != nil {
			return Result{}, problem
		}
	}
	inputs, ok := r.inputs()
	if !ok {
		return Result{}, r.invalid()
	}
	dst := c.Args[0]
	for _, src := range inputs {
		if src == "-" || platform.CheckRegularInput(src) != nil || r.job != "meta" && platform.CheckDistinctPaths(src, dst) != nil {
			return Result{}, r.invalid()
		}
	}
	if r.job != "meta" {
		if _, err := os.Lstat(dst); err == nil {
			return Result{}, r.occupied()
		}
		if (platform.FileOutput{Path: dst}).Check() != nil {
			return Result{}, r.invalid()
		}
	}
	for i, path := range inputs {
		if r.job == "merge-tags" && i == 0 {
			if !validCover(path) {
				return Result{}, r.invalid()
			}
			continue
		}
		if r.job == "import-chapters" && i == 1 {
			r.lines = marks(path, r.duration)
			if len(r.lines) == 0 {
				return Result{}, r.invalid()
			}
			continue
		}
		duration, problem := r.decode(path, true)
		if problem != nil {
			return Result{}, problem
		}
		r.duration += duration
	}
	if r.job != "meta" {
		if c.Flags["dry-run"] == "true" {
			return Result{Text: dst, Dry: true, Folder: r.job == "split" || r.job == "split-fixed"}, nil
		}
	}
	dir, err := os.MkdirTemp("", "audiobook-")
	if err != nil {
		return Result{}, r.failed()
	}
	defer func() { _ = os.RemoveAll(dir) }()
	r.dir = dir
	return r.execute()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func (r request) publish(src string) (Result, *contract.Outcome) {
	dst := r.call.Args[0]
	in, err := os.Open(src)
	if err != nil {
		return Result{}, r.failed()
	}
	expected := sha256.New()
	_, err = io.Copy(expected, in)
	if errors.Join(err, in.Close()) != nil {
		return Result{}, r.failed()
	}
	_, err = (platform.FileOutput{Path: dst}).Publish(func(stage string) error { return copyFile(src, stage) }, func(rd io.Reader) error {
		actual := sha256.New()
		n, e := io.Copy(actual, rd)
		if n == 0 || !slices.Equal(expected.Sum(nil), actual.Sum(nil)) {
			return fs.ErrInvalid
		}
		return e
	})
	if errors.Is(err, fs.ErrExist) {
		return Result{}, r.occupied()
	}
	if err != nil {
		return Result{}, r.failed()
	}
	return Result{Text: dst, Count: 1}, nil
}

func (r request) split(book string) (Result, *contract.Outcome) {
	a := r.call.Args
	format := a[2]
	dir := filepath.Join(r.dir, "parts")
	args := []string{"split", "--output-dir=" + dir}
	if r.job == "split-fixed" {
		format = "mp3"
		args = append(args, "--fixed-length="+a[2])
	}
	args = append(args, "--audio-format="+format, book)
	if _, problem := r.exec("m4b-tool", args...); problem != nil {
		return Result{}, problem
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return Result{}, r.failed()
	}
	var names []string
	for _, f := range files {
		if filepath.Ext(f.Name()) != "."+format {
			continue
		}
		info, e := f.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return Result{}, r.failed()
		}
		names = append(names, f.Name())
	}
	if len(names) == 0 {
		return Result{}, r.failed()
	}
	stage, err := os.MkdirTemp(filepath.Dir(a[0]), ".m4btool-")
	if err != nil {
		return Result{}, r.failed()
	}
	defer func() { _ = os.RemoveAll(stage) }()
	var total float64
	for i, name := range names {
		path := filepath.Join(stage, name)
		if err = copyFile(filepath.Join(dir, name), path); err != nil {
			return Result{}, r.failed()
		}
		length, problem := r.decode(path, false)
		if problem != nil {
			return Result{}, problem
		}
		if r.job == "split-fixed" {
			seconds, _ := strconv.Atoi(a[2])
			if length > float64(seconds)+0.2 || i < len(names)-1 && math.Abs(length-float64(seconds)) > 0.2 {
				return Result{}, r.failed()
			}
		}
		total += length
	}
	if math.Abs(total-r.duration) > 0.2*float64(len(names)) {
		return Result{}, r.failed()
	}
	if r.job == "split" {
		meta, _, problem := r.inspect(book)
		if problem != nil {
			return Result{}, problem
		}
		if meta.Count != len(names) {
			return Result{}, r.failed()
		}
	}
	if err = publishDir(stage, a[0]); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Result{}, r.occupied()
		}
		return Result{}, r.failed()
	}
	return Result{Text: a[0], Count: len(names)}, nil
}
