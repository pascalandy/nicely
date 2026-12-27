// Package client isolates each darktable export from the desktop library.
package client

import (
	"context"
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Request struct {
	Input, Output, XMP string
	Width, Height      int
	Adobe, Overwrite   bool
	Size               image.Point
	Bytes              int64
	edits              []edit
	photo, sidecar     []byte
}

var (
	ErrInvalid  = errors.New("invalid export request")
	ErrOccupied = errors.New("occupied destination")
)

type Problem struct{ Outcome contract.Outcome }

func (*Problem) Error() string { return "darktable process failed" }

func limit(s string) int {
	if s == "" {
		return 65535
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0
	}
	return int(n)
}

func read(path, output string) ([]byte, error) {
	if platform.CheckRegularInput(path) != nil || platform.CheckDistinctPaths(path, output) != nil {
		return nil, ErrInvalid
	}
	return os.ReadFile(path)
}

func (r *Request) prepare(call provider.Call) error {
	r.Width, r.Height = limit(call.Flags["width"]), limit(call.Flags["height"])
	profile := call.Flags["icc-type"]
	r.Adobe = profile == "ADOBERGB"
	if r.Width == 0 || r.Height == 0 || (!r.Adobe && profile != "" && profile != "SRGB") || format(r.Output) == "" {
		return ErrInvalid
	}
	var err error
	r.photo, err = read(r.Input, r.Output)
	if err != nil {
		return ErrInvalid
	}
	if !validPhoto(r.Input, r.photo) {
		return ErrInvalid
	}
	r.XMP = call.Flags["xmp"]
	if r.XMP != "" {
		r.sidecar, err = read(r.XMP, r.Output)
		if err != nil {
			return ErrInvalid
		}
		r.edits, err = history(r.sidecar)
		if err != nil {
			return ErrInvalid
		}
	}
	return nil
}

func (r *Request) render(ctx context.Context, call provider.Call, p wrap.Program, stage string) error {
	// Use plain private names so darktable cannot discover adjacent XMP or expand output templates.
	dir, err := os.MkdirTemp("", "darktable-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	input := filepath.Join(dir, "photo"+strings.ToLower(filepath.Ext(r.Input)))
	if err = os.WriteFile(input, r.photo, 0o600); err != nil {
		return err
	}
	args := []string{platform.FileArg(input)}
	if r.XMP != "" {
		xmp := filepath.Join(dir, "edits.xmp")
		if err = os.WriteFile(xmp, r.sidecar, 0o600); err != nil {
			return err
		}
		args = append(args, xmp)
	}
	profile := "SRGB"
	if r.Adobe {
		profile = "ADOBERGB"
	}
	// Darktable writes .jpg even when asked for .jpeg and rejects uppercase suffixes.
	name := "export.png"
	if format(r.Output) == "jpeg" {
		name = "export.jpg"
	}
	output := filepath.Join(dir, name)
	args = append(args, output, "--icc-type", profile, "--apply-custom-presets", "0", "--verbose")
	for _, name := range []string{"width", "height"} {
		if s := call.Flags[name]; s != "" {
			args = append(args, "--"+name, s)
		}
	}
	p.Args = append(args, "--core", "--configdir", filepath.Join(dir, "config"), "--library", ":memory:", "--disable-opencl")
	p.Env = environment(dir)
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return &Problem{*problem}
	}
	if ended.Exit != 0 || !cleanExport(ended.Stdout, ended.Stderr, r.XMP != "") {
		return errImage
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	return os.WriteFile(stage, raw, 0o600)
}

func (r *Request) Export(ctx context.Context, call provider.Call, manifest []byte, force bool) error {
	if err := r.prepare(call); err != nil {
		return err
	}
	out := platform.FileOutput{Path: r.Output, Replace: force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrOccupied
		}
		return ErrInvalid
	}
	_, err := os.Lstat(r.Output)
	r.Overwrite = err == nil
	p := wrap.Program{Name: "darktable-cli", Manifest: manifest}
	if call.Flags["dry-run"] == "true" {
		dir, err := os.MkdirTemp("", "darktable-probe-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		p.Env = environment(dir)
		if _, problem := wrap.Check(ctx, call, p); problem != nil {
			return &Problem{*problem}
		}
		return nil
	}
	r.Bytes, err = out.Publish(func(stage string) error { return r.render(ctx, call, p, stage) }, r.verify)
	if errors.Is(err, fs.ErrExist) {
		return platform.ErrOutputChanged
	}
	return err
}

// Even the version probe creates config and cache directories.
func environment(dir string) map[string]string {
	return map[string]string{"HOME": dir, "XDG_CONFIG_HOME": dir, "XDG_CACHE_HOME": dir, "XDG_DATA_HOME": dir, "XDG_STATE_HOME": dir, "TMPDIR": dir, "LC_ALL": "C"}
}

// sources/diagnostics.txt shows an ignored operation with exit zero.
// Accept only the history listing and a completed export, with no warnings.
func cleanExport(stdout, stderr []byte, edited bool) bool {
	notice := "notice: no XMP sidecar file nor library path provided, using default settings for export"
	for _, line := range strings.Split(strings.TrimSpace(string(stderr)), "\n") {
		switch line {
		case "", "Fontconfig error: Cannot load default config file: File not found", "hwloc/linux: failed to find sysfs cpu topology directory, aborting linux discovery.":
		case notice:
			if edited {
				return false
			}
		default:
			return false
		}
	}
	lines := strings.Split(strings.TrimSpace(string(stdout)), "\n")
	if len(lines) < 2 || !strings.Contains(lines[len(lines)-1], "[export_job] exported to ") {
		return false
	}
	if !edited {
		return len(lines) == 2 && lines[0] == "[empty history stack]"
	}
	for _, line := range lines[:len(lines)-1] {
		if !strings.HasPrefix(line, "●  ") && !strings.HasPrefix(line, "○  ") {
			return false
		}
	}
	return true
}
