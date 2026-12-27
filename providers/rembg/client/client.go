// Package client runs rembg with an explicit local model and publishes verified PNGs.
package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Request struct {
	Input, Output, Model      string
	Mask, Fine, DryRun, Force bool
}

type Result struct {
	Width, Height, Transparent, Opaque int
	Bytes                              int64
	Overwrite                          bool
}

type Failure struct {
	Part, Path string
	Outcome    *contract.Outcome
}

func (f *Failure) Error() string { return f.Part }

func dimensions(path string) (int, int, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return 0, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	im, _, err := image.Decode(f)
	if err != nil {
		return 0, 0, err
	}
	return im.Bounds().Dx(), im.Bounds().Dy(), nil
}

// Use only the custom loader. Named sessions can retrieve missing weights.
func program(manifest []byte, r Request) wrap.Program {
	extra, _ := json.Marshal(map[string]string{"model_path": r.Model})
	args := []string{"i", "-m", "u2net_custom", "-x", string(extra)}
	if r.Mask {
		args = append(args, "-om")
	}
	if r.Fine {
		args = append(args, "-a")
	}
	dir, _ := filepath.Split(r.Model)
	if dir == "" {
		dir = "."
	}
	// Cold JIT compilation can exceed the SDK version probe deadline.
	return wrap.Program{
		Name: "rembg", Manifest: manifest, Input: r.Input, Timeout: 175 * time.Second,
		Args: append(args, "--", platform.FileArg(r.Input)),
		Env:  map[string]string{"U2NET_HOME": dir, "NUMBA_CACHE_DIR": os.TempDir(), "NUMBA_DISABLE_JIT": "1", "OMP_NUM_THREADS": "2"},
	}
}

func Run(ctx context.Context, call provider.Call, manifest []byte, r Request) (Result, error) {
	var res Result
	if filepath.Ext(r.Model) != ".onnx" || platform.CheckRegularInput(r.Model) != nil {
		return res, &Failure{Part: "model", Path: r.Model}
	}
	w, h, err := dimensions(r.Input)
	if err != nil || r.Input == "-" {
		return res, &Failure{Part: "input", Path: r.Input}
	}
	res.Width, res.Height = w, h
	bad := &Failure{Part: "output", Path: r.Output}
	if r.Output == "-" || platform.CheckDistinctPaths(r.Input, r.Output) != nil || platform.CheckDistinctPaths(r.Model, r.Output) != nil {
		return res, bad
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return res, fs.ErrExist
		}
		return res, bad
	}
	_, err = os.Lstat(r.Output)
	res.Overwrite = err == nil
	p := program(manifest, r)
	if r.DryRun {
		if _, fail := wrap.Check(ctx, call, p); fail != nil {
			return res, &Failure{Outcome: fail}
		}
		return res, nil
	}
	produce := func(path string) error {
		p.Args = append(p.Args, platform.FileArg(path))
		ended, fail := wrap.Exec(ctx, call, p)
		if fail != nil {
			return &Failure{Outcome: fail}
		}
		if ended.Exit != 0 {
			failure := ended.Failed()
			return &Failure{Outcome: &failure}
		}
		return nil
	}
	res.Bytes, err = out.Publish(produce, func(reader io.Reader) error { return res.verify(reader, r.Mask) })
	return res, err
}

func (r *Result) verify(reader io.Reader, mask bool) error {
	b := bufio.NewReader(reader)
	im, err := png.Decode(b)
	if err != nil {
		return err
	}
	if _, err = b.ReadByte(); !errors.Is(err, io.EOF) || im.Bounds() != image.Rect(0, 0, r.Width, r.Height) {
		return fs.ErrInvalid
	}
	_, gray := im.(*image.Gray)
	_, rgba := im.(*image.NRGBA)
	if (mask && !gray) || (!mask && !rgba) {
		return fs.ErrInvalid
	}
	for y := 0; y < r.Height; y++ {
		for x := 0; x < r.Width; x++ {
			v, _, _, a := im.At(x, y).RGBA()
			if mask {
				a = v
			}
			switch a {
			case 0:
				r.Transparent++
			case 65535:
				r.Opaque++
			}
		}
	}
	return nil
}
