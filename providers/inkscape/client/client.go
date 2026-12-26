// Package client runs Inkscape on checked private copies of local drawings.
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
	"github.com/pascalandy/nicely/sdk/pdf"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	BadInput contract.Code = "INKSCAPE_INPUT_INVALID"
	Conflict contract.Code = "INKSCAPE_OUTPUT_CONFLICT"
)

var (
	ErrDrawing  = errors.New("invalid drawing")
	ErrOptions  = errors.New("invalid options")
	ErrResult   = errors.New("incomplete result")
	ErrOccupied = errors.New("occupied destination")
)

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "program failed" }

type Result struct {
	Format        string
	Bytes         int64
	Width, Height int
	Overwrite     bool
	Objects       []Box
}

func options(verb, output string, f map[string]string) (string, []string, error) {
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(output)), ".")
	var args []string
	switch verb {
	case "bounds":
		return "", []string{"--query-all"}, nil
	case "render", "object":
		if format != "png" {
			return "", nil, ErrOptions
		}
		if verb == "object" {
			id := f["id"]
			if id == "" || strings.ContainsAny(id, ";,\r\n") {
				return "", nil, ErrOptions
			}
			args = []string{"--export-id=" + id, "--export-id-only"}
		} else {
			for _, key := range []string{"width", "height", "dpi"} {
				if v := f[key]; v != "" {
					n, err := strconv.Atoi(v)
					if err != nil || n < 1 || n > 100000 || len(args) > 0 {
						return "", nil, ErrOptions
					}
					args = append(args, "--export-"+key+"="+strconv.Itoa(n))
				}
			}
		}
	case "vector":
		if format == "pdf" {
			args = append(args, "--export-pdf-version=1.4")
		}
		switch format {
		case "pdf", "ps", "eps", "emf", "wmf":
		default:
			return "", nil, ErrOptions
		}
	case "page", "plain", "clean", "outline":
		if format != "svg" {
			return "", nil, ErrOptions
		}
		args = []string{"--export-plain-svg"}
		switch verb {
		case "page":
			n, err := strconv.ParseUint(f["number"], 10, 31)
			if err != nil || n == 0 {
				return "", nil, ErrOptions
			}
			args = append(args, "--pdf-poppler", "--pages="+strconv.FormatUint(n, 10))
		case "clean":
			args = append(args, "--vacuum-defs")
		case "outline":
			args = append(args, "--export-text-to-path")
		}
	default:
		return "", nil, ErrOptions
	}
	return format, append(args, "--export-type="+format), nil
}

// Run rehearses writes under a temporary destination in dry-run mode.
func Run(ctx context.Context, call provider.Call, manifest []byte, force bool) (Result, error) {
	var r Result
	verb := strings.TrimPrefix(call.Path, "inkscape ")
	input := call.Args[0]
	out := platform.FileOutput{Replace: force}
	if verb != "bounds" {
		out.Path = call.Args[1]
	}
	format, args, err := options(verb, out.Path, call.Flags)
	if err != nil || input == "-" || platform.CheckRegularInput(input) != nil || platform.CheckDistinctPaths(input, out.Path) != nil {
		return r, ErrOptions
	}
	r.Format = format
	if format != "" {
		if err := out.Check(); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return r, ErrOccupied
			}
			return r, ErrOptions
		}
		_, err := os.Lstat(out.Path)
		r.Overwrite = err == nil
	}
	p := wrap.Program{Name: "inkscape", Manifest: manifest, Env: map[string]string{"LC_ALL": "C", "LANGUAGE": ""}}
	produce := func(stage string) error {
		if _, problem := wrap.Check(ctx, call, p); problem != nil {
			return &Failure{*problem}
		}
		raw, err := os.ReadFile(input)
		if err != nil {
			return ErrOptions
		}
		name := "input.svg"
		if verb == "page" {
			name = "input.pdf"
			if pdf.Verify(raw) != nil {
				return ErrDrawing
			}
		} else if checkSVG(raw, true, false) != nil {
			return ErrDrawing
		}
		dir, err := os.MkdirTemp("", "ncly-inkscape-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		src := filepath.Join(dir, name)
		if err := os.WriteFile(src, raw, 0o600); err != nil {
			return err
		}
		dst := filepath.Join(dir, "result."+format)
		p.Args = append([]string{}, args...)
		if format != "" {
			p.Args = append(p.Args, "--export-filename="+dst)
		}
		p.Args = append(p.Args, platform.FileArg(src))
		p.Env["INKSCAPE_PROFILE_DIR"] = filepath.Join(dir, "profile")
		ended, problem := wrap.Exec(ctx, call, p)
		if problem != nil {
			return &Failure{*problem}
		}
		if err := diagnostics(string(ended.Stderr)); err != nil {
			return err
		}
		if ended.Exit != 0 {
			return ErrResult
		}
		if format == "" {
			r.Objects, err = parseBoxes(string(ended.Stdout))
			return err
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			return ErrResult
		}
		return os.WriteFile(stage, data, 0o600)
	}
	if format == "" {
		err := produce("")
		return r, err
	}
	if call.Flags["dry-run"] == "true" {
		dir, err := os.MkdirTemp("", "ncly-plan-")
		if err != nil {
			return r, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		out = platform.FileOutput{Path: filepath.Join(dir, "plan")}
	}
	r.Bytes, err = out.Publish(produce, func(reader io.Reader) error {
		raw, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		return r.verify(raw, verb, call.Flags)
	})
	if errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	return r, err
}

// sources/probes.txt records the two harmless startup warnings and silent fallbacks.
func diagnostics(stderr string) error {
	for line := range strings.SplitSeq(stderr, "\n") {
		if strings.HasPrefix(line, "Fontconfig error: Cannot load default config file") {
			continue
		}
		if strings.HasPrefix(line, "Exporting only object with id=") && strings.HasSuffix(line, "all other objects hidden.") {
			continue
		}
		if strings.TrimSpace(line) == "" || strings.Contains(line, "Failed to wrap object of type 'PangoFT2FontMap'") || strings.Contains(line, "Failed to wrap object of type 'GtkRecentManager'") {
			continue
		}
		for _, s := range []string{"Malformed SVG path", "No pages selected", "was not found in the document", "parser error", "URI::getContents failed"} {
			if strings.Contains(line, s) {
				return ErrDrawing
			}
		}
		return ErrResult
	}
	return nil
}
