// Package client renders local HTML with a disposable shotscraper profile.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrUsage    = errors.New("invalid local path")
	ErrOccupied = errors.New("occupied output")
	errRender   = errors.New("invalid render")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "shotscraper unavailable or interrupted" }

type Result struct {
	Bytes     int64
	Overwrite bool
}

type Client struct{ Disconnected func() bool }

func (cl Client) Run(ctx context.Context, c provider.Call, manifest []byte, force bool) (Result, error) {
	var r Result
	p := wrap.Program{Name: "shot-scraper", Manifest: manifest}
	if _, fail := wrap.Check(ctx, c, p); fail != nil {
		return r, &Failure{*fail}
	}
	if c.Path == "shotscraper mp4" {
		if _, fail := wrap.Check(ctx, c, wrap.Program{Name: "ffmpeg", Manifest: manifest}); fail != nil {
			return r, &Failure{*fail}
		}
	}
	input, dest := c.Args[0], c.Args[1]
	ext := strings.ToLower(filepath.Ext(input))
	if strings.HasPrefix(input, "//") || strings.Contains(input, ":") || ((c.Path == "shotscraper javascript" || c.Path == "shotscraper crop") && (len(c.Args) != 3 || strings.TrimSpace(c.Args[2]) == "")) {
		return r, ErrUsage
	}
	if (ext != ".html" && ext != ".htm") || platform.CheckRegularInput(input) != nil || dest == "-" || platform.CheckDistinctPaths(input, dest) != nil {
		return r, ErrUsage
	}
	data, err := os.ReadFile(input)
	if err != nil || len(bytes.TrimSpace(data)) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return r, ErrUsage
	}
	out := platform.FileOutput{Path: dest, Replace: force}
	if err = out.Check(); errors.Is(err, fs.ErrExist) {
		return r, ErrOccupied
	} else if err != nil {
		return r, ErrUsage
	}
	_, err = os.Lstat(dest)
	r.Overwrite = err == nil
	if !cl.Disconnected() {
		return r, errRender
	}
	if c.Flags["dry-run"] == "true" {
		return r, nil
	}
	real, err := filepath.EvalSymlinks(platform.FileArg(input))
	if err != nil {
		return r, ErrUsage
	}
	absolute, err := filepath.Abs(real)
	if err != nil {
		return r, err
	}
	page := absolute
	produce := func(path string) error { return render(ctx, c, p, page, path) }
	r.Bytes, err = out.Publish(produce, func(src io.Reader) error { return verify(c.Path, src) })
	if errors.Is(err, fs.ErrExist) {
		return r, ErrOccupied
	}
	return r, err
}

func Disconnected() bool {
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, i := range interfaces {
		if i.Flags&net.FlagLoopback == 0 && i.Flags&net.FlagUp != 0 {
			return false
		}
	}
	return true
}

func render(ctx context.Context, c provider.Call, p wrap.Program, page, path string) error {
	dir, err := os.MkdirTemp("", "shotscraper-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p.Env = map[string]string{"PLAYWRIGHT_BROWSERS_PATH": "0", "HOME": dir, "XDG_CACHE_HOME": dir, "XDG_CONFIG_HOME": dir, "NODE_OPTIONS": "", "PYTHONPATH": "", "PYTHONNOUSERSITE": "1"}
	p.Timeout = 60 * time.Second
	cmd := strings.TrimPrefix(c.Path, "shotscraper ")
	output := filepath.Join(dir, "result")
	p.Args = []string{cmd, page, "-o", output}
	switch cmd {
	case "shot", "crop", "requests":
		p.Args = []string{"shot", page, "-w", "1280", "-h", "720", "--format", "png", "-o", output}
		if cmd == "crop" {
			p.Args = append(p.Args, "--selector", c.Args[2])
		}
		if cmd == "requests" {
			p.Args = append(p.Args, "--log-requests", dir+"/requests")
		}
	case "javascript":
		p.Args = []string{cmd, "-o", output, "--", page, c.Args[2]}
	case "extract":
		p.Args = []string{"har", page, "-x", "-o", dir + "/trace.har"}
	case "video", "multi", "mp4":
		config := dir + "/config.yml"
		if err = configure(cmd, page, dir, config); err != nil {
			return err
		}
		p.Args = []string{cmd, config}
		switch cmd {
		case "mp4":
			p.Args = []string{"video", config, "--mp4", "-o", output + ".webm"}
			output += ".mp4"
		case "video":
			output += ".webm"
			p.Args = append(p.Args, "-o", output)
		}
	}
	ended, fail := wrap.Exec(ctx, c, p)
	if fail != nil {
		return &Failure{*fail}
	}
	if ended.Exit != 0 {
		return errRender
	}
	switch cmd {
	case "requests":
		output = dir + "/requests"
	case "extract", "multi":
		return bundle(cmd, dir, path)
	}
	return copyResult(output, path)
}

func configure(cmd, page, dir, path string) error {
	type object = map[string]any
	var config any = object{"url": page, "scenes": []object{{"do": []object{{"pause": 1}}}}}
	if cmd == "multi" {
		config = []object{{"url": page, "width": 320, "height": 180, "output": dir + "/small.png"}, {"url": page, "width": 640, "height": 360, "output": dir + "/large.png"}}
	}
	b, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func copyResult(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return errors.Join(err, out.Close())
}
