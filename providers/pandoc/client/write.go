package client

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const limit = 64 << 20

type Job struct {
	content                   []byte
	entries                   int
	Exists                    bool
	old                       fs.FileInfo
	program                   wrap.Program
	op, input, from, to, path string
}

func mediaReader(s string) bool {
	switch s {
	case "docx", "odt", "pptx", "epub":
		return true
	}
	return false
}

func Plan(ctx context.Context, c provider.Call, manifest []byte) (Job, *contract.Outcome) {
	j := Job{op: strings.TrimPrefix(c.Path, "pandoc "), input: c.Args[0], path: c.Flags["output"], from: cmp.Or(c.Flags["from"], "markdown"), to: cmp.Or(c.Flags["to"], "html")}
	bad := func() (Job, *contract.Outcome) { _, o := invalid(c); return Job{}, o }
	if j.path == "-" || j.path == "" || !conversionFormat.MatchString(j.from) || !conversionFormat.MatchString(j.to) {
		return bad()
	}
	if j.op == "reference" {
		switch j.input {
		case "reference.docx", "reference.pptx", "reference.odt":
			j.to = strings.TrimPrefix(j.input, "reference.")
		default:
			return bad()
		}
	} else if j.input == "-" || platform.CheckRegularInput(j.input) != nil || platform.CheckDistinctPaths(j.input, j.path) != nil {
		return bad()
	}
	switch j.op {
	case "pdf":
		j.to = "pdf"
	case "extract":
		j.from = cmp.Or(c.Flags["from"], "docx")
		if !mediaReader(j.from) {
			return bad()
		}
		j.to = "media"
	case "export":
		if base(j.to) == "pdf" || base(j.to) == "media" {
			return bad()
		}
	}
	out := platform.FileOutput{Path: j.path}
	if err := out.Check(); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return bad()
		}
		j.old, err = os.Lstat(j.path)
		if err != nil || !j.old.Mode().IsRegular() {
			return bad()
		}
		j.Exists = true
	}
	j.program = wrap.Program{Name: "pandoc", Manifest: manifest, Timeout: 30 * time.Second, OutputLimit: limit, Env: map[string]string{"LC_ALL": "C.UTF-8", "LUA_INIT": "", "LUA_INIT_5_4": "", "PANDOC_DATA_DIR": "/dev/null", "XDG_DATA_HOME": "/dev/null", "HOME": "/dev/null"}}
	if _, o := wrap.Check(ctx, c, j.program); o != nil {
		return Job{}, o
	}
	if j.op == "pdf" {
		p := j.program
		p.Name = "typst"
		if _, o := wrap.Check(ctx, c, p); o != nil {
			return Job{}, o
		}
	}
	return j, nil
}

func base(s string) string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '+' || r == '-' })[0]
}

// Prepare renders once in private scratch space in both modes.
func (j *Job) Prepare(ctx context.Context, c provider.Call) *contract.Outcome {
	fail := func() *contract.Outcome {
		o := provider.Fail(c, contract.Runtime, "pandoc.failure", "pandoc.hint", nil)
		return &o
	}
	dir, err := os.MkdirTemp("", "ncly-pandoc-")
	if err != nil {
		return fail()
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if j.op != "reference" {
		j.input, err = snapshot(dir, j.input, j.from)
		if err != nil {
			_, o := invalid(c)
			return o
		}
	}
	content, o := j.render(ctx, c, dir+"/")
	if o != nil {
		return o
	}
	entries, err := validate(base(j.to), content)
	if err != nil || len(content) > limit {
		return fail()
	}
	j.content, j.entries = content, entries
	return nil
}

func (j Job) Publish(ctx context.Context, c provider.Call) (map[string]any, *contract.Outcome, error) {
	out := platform.FileOutput{Path: j.path, Replace: j.Exists}
	var problem *contract.Outcome
	produce := func(path string) error {
		current, err := os.Lstat(j.path)
		if j.Exists && (err != nil || !os.SameFile(j.old, current) || j.old.Size() != current.Size() || j.old.ModTime() != current.ModTime() || j.old.Mode() != current.Mode()) || !j.Exists && !errors.Is(err, fs.ErrNotExist) {
			return platform.ErrOutputChanged
		}
		// Let FileOutput observe the destination throughout rendering and verification.
		if problem = j.Prepare(ctx, c); problem != nil {
			return fs.ErrInvalid
		}
		if len(j.content) == 0 || ctx.Err() != nil {
			return fs.ErrInvalid
		}
		return os.WriteFile(path, j.content, 0o600)
	}
	verify := func(r io.Reader) error {
		b, err := io.ReadAll(io.LimitReader(r, limit+1))
		if err != nil || !bytes.Equal(b, j.content) || len(b) > limit {
			return fs.ErrInvalid
		}
		return ctx.Err()
	}
	size, err := out.Publish(produce, verify)
	return map[string]any{"output": j.path, "bytes": size, "entries": j.entries, "crc32": int64(crc32.ChecksumIEEE(j.content))}, problem, err
}

// PrivateOutputs runs once at provider startup, before starting workers.
// Preserve any stricter owner restrictions from the invoking process.
func PrivateOutputs() {
	old := syscall.Umask(0o077)
	syscall.Umask(old | 0o077)
}
