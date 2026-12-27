// Package client renders local HTML with a disposable Chromium profile.
package client

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/pdf"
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

func (*Failure) Error() string { return "Chromium unavailable or interrupted" }

type Result struct {
	Bytes     int64
	Overwrite bool
}

func Run(ctx context.Context, c provider.Call, manifest []byte, force bool) (Result, error) {
	var r Result
	p := wrap.Program{Name: "chromium", Manifest: manifest}
	if _, fail := wrap.Check(ctx, c, p); fail != nil {
		return r, &Failure{*fail}
	}
	input, dest := c.Args[0], c.Args[1]
	ext := strings.ToLower(filepath.Ext(input))
	if (ext != ".html" && ext != ".htm") || strings.Contains(input, "://") || platform.CheckRegularInput(input) != nil || dest == "-" || platform.CheckDistinctPaths(input, dest) != nil {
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
	page := (&url.URL{Scheme: "file", Path: absolute}).String()
	produce := func(path string) error { return render(ctx, c, p, page, path) }
	r.Bytes, err = out.Publish(produce, func(src io.Reader) error { return verify(c.Path, src) })
	if errors.Is(err, fs.ErrExist) {
		return r, ErrOccupied
	}
	return r, err
}

func render(ctx context.Context, c provider.Call, p wrap.Program, page, path string) error {
	dir, err := os.MkdirTemp("", "chromium-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p.Env = map[string]string{"HOME": dir, "XDG_CONFIG_HOME": dir, "XDG_CACHE_HOME": dir, "CHROMIUM_FLAGS": "", "http_proxy": "", "https_proxy": "", "all_proxy": ""}
	p.Args = []string{"--headless", "--user-data-dir=" + dir, "--host-resolver-rules=MAP * ~NOTFOUND", "--disable-background-networking", "--disable-component-update", "--no-first-run", "--no-proxy-server", "--disable-quic", "--disable-sync"}
	switch c.Path {
	case "chromium pdf":
		p.Args = append(p.Args, "--print-to-pdf="+path)
	case "chromium png":
		p.Args = append(p.Args, "--screenshot="+path, "--window-size=1280,720")
	case "chromium dom":
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		p.Stdout = f
		p.Args = append(p.Args, "--dump-dom")
	}
	p.Args = append(p.Args, page)
	ended, fail := wrap.Exec(ctx, c, p)
	if fail != nil {
		return &Failure{*fail}
	}
	if ended.Exit != 0 {
		return errRender
	}
	return nil
}

func verify(command string, src io.Reader) error {
	b, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	switch command {
	case "chromium pdf":
		return pdf.Verify(b)
	case "chromium png":
		r := bytes.NewReader(b)
		cfg, err := png.DecodeConfig(r)
		if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
			return errRender
		}
		r.Reset(b)
		if _, err = png.Decode(r); err != nil || r.Len() != 0 {
			return errRender
		}
	case "chromium dom":
		b = bytes.TrimSpace(b)
		if !utf8.Valid(b) || !bytes.HasSuffix(b, []byte("</html>")) || (!bytes.HasPrefix(b, []byte("<html")) && !bytes.HasPrefix(b, []byte("<!DOCTYPE"))) {
			return errRender
		}
	}
	return nil
}
