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

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// PackRequest describes new archives. Each one takes its own inputs.
type PackRequest struct {
	Format string
	// Level is the compression level of 7z, or nil.
	Level   *int
	DryRun  bool
	Outputs []Pack
}

// Pack is one new archive: Inputs are files and folders to pack, or the one archive to repack.
type Pack struct {
	Path   string
	Inputs []string
	// Force allows the replacement of an existing output.
	Force bool
}

// Packed describes one published archive, or the plan of a dry run.
type Packed struct {
	Path, From, Format string
	Written, Before    int64
	Overwrite          bool
	Totals
	stage string
}

// plan is one output before its work.
type plan struct {
	out platform.FileOutput
	f   format
	// was is the output before the work. --force allows the replacement of that file only.
	was state
	Pack
}

// state is a file at one moment. Its change time moves with each write and each rename.
type state struct {
	info    fs.FileInfo
	changed int64
}

// stateOf gives an empty state without a file.
func stateOf(path string) state {
	info, err := os.Lstat(path)
	var st unix.Stat_t
	if err != nil || unix.Lstat(path, &st) != nil {
		return state{}
	}
	return state{info, st.Ctim.Nano()}
}

func (s state) same(path string) bool {
	now := stateOf(path)
	return now.info != nil && os.SameFile(s.info, now.info) && s.changed == now.changed
}

// plans checks every output before any work.
func (r PackRequest) plans() ([]plan, error) {
	var all []plan
	for i, o := range r.Outputs {
		p := plan{out: platform.FileOutput{Path: o.Path, Replace: o.Force}, Pack: o}
		_, f, known := splitName(o.Path[strings.LastIndexByte(o.Path, '/')+1:])
		if r.Format != "" {
			var err error
			if f, err = parseFormat(r.Format); err != nil {
				return nil, err
			}
		} else if !known {
			return nil, fail(CodeUnsupportedFormat, "unsupported_format", o.Path)
		}
		p.f = f
		if err := f.writable(o.Path); err != nil {
			return nil, err
		}
		for _, input := range o.Inputs {
			if err := platform.CheckDistinctPaths(input, o.Path); err != nil {
				return nil, invalid("output", "%s", err)
			}
		}
		for _, other := range r.Outputs[:i] {
			if err := platform.CheckDistinctPaths(other.Path, o.Path); err != nil {
				return nil, invalid("archives", "two inputs give the output %s", o.Path)
			}
		}
		if err := p.out.Check(); err != nil {
			return nil, mapOutput(o.Path, err)
		}
		p.was = stateOf(o.Path)
		if p.was.info != nil && !o.Force {
			// Another program made it after the check.
			return nil, &OverwriteError{o.Path}
		}
		p.out.Replace = p.was.info != nil
		all = append(all, p)
	}
	return all, nil
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, "output_conflict", path)
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid):
		return invalid("output", "%s", err)
	}
	return err
}

type maker func(p plan, work string) (Packed, error)

// produce makes every archive in the temporary folder, checks it there, then publishes all of them.
func (c *Client) produce(r PackRequest, all []plan, do maker) ([]Packed, error) {
	work, err := workFolder(os.TempDir())
	if err != nil {
		return nil, err
	}
	defer removeTree(work)
	var done []Packed
	for i, p := range all {
		dir := work + "/" + strconv.Itoa(i)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return nil, err
		}
		res, err := do(p, dir)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(res.stage)
		if err != nil {
			return nil, errShape(p.Path, "atool wrote no file")
		}
		res.Path, res.Format, res.Written, res.Overwrite = p.Path, p.f.name, info.Size(), p.was.info != nil
		done = append(done, res)
	}
	if r.DryRun {
		return done, nil
	}
	for i, p := range all {
		if err := release(p, done[i].stage); err != nil {
			return nil, err
		}
	}
	return done, nil
}

// release publishes one checked file through the SDK.
func release(p plan, stage string) error {
	sum, err := digest(stage)
	if err != nil {
		return err
	}
	_, err = p.out.Publish(
		func(private string) error { return copyFile(stage, private) },
		func(content io.Reader) error {
			h := sha256.New()
			if _, err := io.Copy(h, content); err != nil {
				return err
			}
			if !bytes.Equal(h.Sum(nil), sum) {
				return errShape(p.Path, "the checked file changed")
			}
			if p.out.Replace && !p.was.same(p.Path) {
				return platform.ErrOutputChanged
			}
			return nil
		},
	)
	if errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	if err != nil {
		return mapOutput(p.Path, err)
	}
	return nil
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

// Create packs files and folders. It extracts each new archive again to compare every member with its source.
func (c Client) Create(ctx context.Context, call provider.Call, r PackRequest) ([]Packed, error) {
	if err := c.Check(ctx, call); err != nil {
		return nil, err
	}
	all, err := r.plans()
	if err != nil {
		return nil, err
	}
	loads := map[string]load{}
	for _, p := range all {
		if r.Level != nil && (p.f.name != "7z" || *r.Level < 0 || *r.Level > 9) {
			return nil, invalid("level", "--level takes 0 to 9, for a 7z archive only")
		}
		if err := c.helpers(ctx, call, append(p.f.writers, p.f.readers...)...); err != nil {
			return nil, err
		}
		if loads[p.Path], err = readInputs(p); err != nil {
			return nil, err
		}
	}
	return c.produce(r, all, func(p plan, work string) (Packed, error) {
		l := loads[p.Path]
		res := Packed{stage: work + "/result." + p.f.name}
		args := []string{"--quiet", "--add", "--format=" + p.f.name}
		if p.f.name == "7z" {
			// 7z would read a * in the name of an input as a pattern.
			args = append(args, "--format-option=-spd")
			if r.Level != nil {
				args = append(args, "--format-option=-mx="+strconv.Itoa(*r.Level))
			}
		}
		args = append(append(args, "--", res.stage), l.args...)
		err := within(l.base, func() error {
			_, err := c.run(ctx, call, p.Path, nil, args...)
			return err
		})
		if err != nil {
			return res, packing(p.Path, err)
		}
		made, err := c.reopen(ctx, call, p, res.stage, work+"/check")
		if err != nil {
			return res, err
		}
		if p.f.stream() {
			res.Totals = made.Totals
			res.Before = made.Bytes
			return res, sameContent(p.Path, l.members[0].path, made.members[0].path)
		}
		for _, m := range l.members {
			res.count(m.kind, m.size)
		}
		res.Before = res.Bytes
		return res, sameTree(p.Path, l.members, made.members)
	})
}

// reopen extracts a new archive in a private folder.
func (c *Client) reopen(ctx context.Context, call provider.Call, p plan, stage, dir string) (unpacked, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return unpacked{}, err
	}
	a, err := c.open(ctx, call, stage, p.f.name)
	if err != nil {
		return unpacked{}, packing(p.Path, err)
	}
	made, err := c.unpack(ctx, call, a, ExtractRequest{Direct: true}, dir)
	return made, packing(p.Path, err)
}
