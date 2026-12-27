// Package client runs the local resvg executable and validates its replies.
package client

import (
	"context"
	"errors"
	"io"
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

var (
	ErrInput    = errors.New("invalid SVG or selection")
	ErrUsage    = errors.New("invalid option or path")
	ErrOccupied = errors.New("destination exists")
	ErrConflict = errors.New("destination changed")
	errReply    = errors.New("invalid resvg response")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "resvg unavailable or interrupted" }

type Result struct {
	Boxes                  []Box
	Fonts                  []string
	Times                  []float64
	Width, Height, Visible int
	Bytes                  int64
	Overwrite              bool
}

func arguments(verb string, call provider.Call) ([]string, error) {
	switch verb {
	case "fonts":
		return []string{"--list-fonts"}, nil
	case "objects":
		return []string{"--query-all"}, nil
	case "bounds":
		return []string{"--query-bbox"}, nil
	case "drawing":
		return []string{"--export-area-drawing"}, nil
	case "profile":
		return []string{"--perf"}, nil
	case "object", "page":
		id := call.Args[1]
		if strings.TrimSpace(id) == "" {
			return nil, ErrUsage
		}
		args := []string{"--export-id=" + id}
		if verb == "page" {
			args = append(args, "--export-area-page")
		}
		return args, nil
	}
	var args []string
	sized := false
	for _, key := range []string{"width", "height", "zoom", "dpi", "background", "languages", "stylesheet"} {
		v, ok := call.Flags[key]
		if !ok {
			continue
		}
		if strings.TrimSpace(v) == "" {
			return nil, ErrUsage
		}
		switch key {
		case "width", "height", "zoom", "dpi":
			n, err := strconv.ParseFloat(v, 32)
			if err != nil || !(n > 0) || strings.ContainsAny(v, "xX_pP") {
				return nil, ErrUsage
			}
			if key == "dpi" {
				if n < 10 || n > 4000 {
					return nil, ErrUsage
				}
			} else {
				if sized || n > 32768 {
					return nil, ErrUsage
				}
				sized = true
			}
			if key != "zoom" {
				if _, err := strconv.ParseUint(v, 10, 32); err != nil {
					return nil, ErrUsage
				}
			}
		case "stylesheet":
			v = platform.FileArg(v)
		}
		args = append(args, "--"+key+"="+v)
	}
	return args, nil
}

// Run checks the same input and decodes the same result in both modes.
func Run(ctx context.Context, call provider.Call, manifest []byte, force bool) (Result, error) {
	var r Result
	verb := strings.TrimPrefix(call.Path, "resvg ")
	args, err := arguments(verb, call)
	if err != nil {
		return r, err
	}
	p := wrap.Program{Name: "resvg", Manifest: manifest, Env: map[string]string{"LC_ALL": "C"}}
	if _, fail := wrap.Check(ctx, call, p); fail != nil {
		return r, &Failure{*fail}
	}
	if verb != "fonts" {
		if call.Args[0] == "-" || platform.CheckRegularInput(call.Args[0]) != nil {
			return r, ErrUsage
		}
		args = append(args, platform.FileArg(call.Args[0]))
	}
	p.Args = args
	run := func(stage string) error {
		if stage != "" {
			p.Args = append(p.Args, platform.FileArg(stage))
		}
		ended, fail := wrap.Exec(ctx, call, p)
		if fail != nil {
			return &Failure{*fail}
		}
		if ended.Exit != 0 {
			return classify(string(ended.Stderr))
		}
		if len(ended.Stderr) > 0 {
			return errReply
		}
		return r.parse(verb, string(ended.Stdout))
	}
	if len(call.Args) < 2 {
		err = run("")
		return r, err
	}
	path := call.Args[len(call.Args)-1]
	if path == "-" || platform.CheckDistinctPaths(call.Args[0], path) != nil {
		return r, ErrUsage
	}
	if css := call.Flags["stylesheet"]; css != "" && (platform.CheckRegularInput(css) != nil || platform.CheckDistinctPaths(css, path) != nil) {
		return r, ErrUsage
	}
	out := platform.FileOutput{Path: path, Replace: force}
	if err = out.Check(); errors.Is(err, fs.ErrExist) {
		return r, ErrOccupied
	} else if err != nil {
		return r, ErrUsage
	}
	_, statErr := os.Lstat(path)
	r.Overwrite = statErr == nil
	verify := func(src io.Reader) error { return r.decode(src, call.Flags) }
	if call.Flags["dry-run"] == "true" {
		dir, err := os.MkdirTemp("", "resvg-")
		if err != nil {
			return r, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		out = platform.FileOutput{Path: filepath.Join(dir, "preview.png")}
	}
	r.Bytes, err = out.Publish(run, verify)
	if errors.Is(err, fs.ErrExist) {
		return r, ErrOccupied
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return r, ErrConflict
	}
	return r, err
}

// Observed diagnostics in sources/probes.txt. Unknown errors stay runtime failures.
func classify(stderr string) error {
	for line := range strings.SplitSeq(stderr, "\n") {
		if !strings.HasPrefix(line, "Error: ") {
			continue
		}
		if line == "Error: SVG has an invalid size." {
			return ErrInput
		}
		for _, pattern := range []string{"Error: provided data has a malformed GZip content", "Error: unexpected end of stream", "Error: SVG doesn't have '", "Error: the file has no valid ID", "Error: SVG has no content", "Error: unknown token at", "Error: expected '", "Error: the document does not have a root node"} {
			if strings.HasPrefix(line, pattern) {
				return ErrInput
			}
		}
		if strings.HasPrefix(line, "Error: failed to parse '") {
			return ErrUsage
		}
		break
	}
	return errReply
}
