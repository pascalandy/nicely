// Package client renders a snapshot of one local Marp deck.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrNoNotes = errors.New("no presenter notes")
	ErrInvalid = errors.New("invalid deck or destination")
	errFormat  = errors.New("invalid Marp output")
)

type Result struct {
	Bytes     int64
	Files     int
	Overwrite bool
	Problem   *contract.Outcome
}

type request struct {
	verb, output, option, ext string
	deck, css                 []byte
}

func snapshot(path, output string) ([]byte, error) {
	if platform.CheckRegularInput(path) != nil || platform.CheckDistinctPaths(path, output) != nil {
		return nil, ErrInvalid
	}
	b, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(b) || len(bytes.TrimSpace(b)) == 0 || bytes.IndexByte(b, 0) >= 0 {
		return nil, ErrInvalid
	}
	return b, nil
}

func prepare(call provider.Call) (request, error) {
	r := request{verb: strings.TrimPrefix(call.Path, "marpcli ")}
	if len(call.Args) < 2 {
		return r, ErrInvalid
	}
	r.output = call.Args[1]
	var err error
	r.deck, err = snapshot(call.Args[0], r.output)
	if err != nil {
		return r, err
	}
	if header := frontMatter.FindSubmatch(r.deck); header != nil && themePath.Match(header[1]) {
		return r, ErrInvalid
	}
	if len(call.Args) > 2 {
		r.option = call.Args[2]
	}
	switch r.verb {
	case "html":
		r.ext = "html"
	case "theme":
		r.ext = "html"
		switch r.option {
		case "default", "gaia", "uncover":
			// Marp resolves existing paths before built-in names.
			if _, e := os.Lstat(r.option); !os.IsNotExist(e) {
				return r, ErrInvalid
			}
		default:
			r.css, err = snapshot(r.option, r.output)
			if externalCSS(string(r.css)) {
				return r, ErrInvalid
			}
		}
	case "pdf", "annotated":
		r.ext = "pdf"
	case "pptx":
		r.ext = "pptx"
	case "notes":
		r.ext = "txt"
	case "image", "images":
		if r.option != "png" && r.option != "jpeg" {
			return r, ErrInvalid
		}
		r.ext = r.option
	default:
		return r, ErrInvalid
	}
	return r, err
}

func Write(ctx context.Context, call provider.Call, manifest []byte, force bool) (Result, error) {
	var res Result
	r, err := prepare(call)
	if err != nil {
		return res, err
	}
	dest := platform.FileOutput{Path: r.output, Replace: force}
	if err = dest.Check(); err != nil {
		if errors.Is(err, os.ErrExist) {
			return res, err
		}
		return res, ErrInvalid
	}
	_, err = os.Lstat(r.output)
	res.Overwrite = err == nil
	program := wrap.Program{Name: "marp", Manifest: manifest, Env: map[string]string{"CHROME_PATH": "", "LC_ALL": "C"}}
	if _, res.Problem = wrap.Check(ctx, call, program); res.Problem != nil {
		return res, nil
	}
	if r.ext != "html" {
		check, problem := wrap.Check(ctx, call, wrap.Program{Name: "chromium", Manifest: manifest})
		if problem != nil {
			res.Problem = problem
			return res, nil
		}
		program.Env["CHROME_PATH"] = check.Path
	}
	dry := call.Flags["dry-run"] == "true"
	input, err := filepath.Abs(call.Args[0])
	if err != nil {
		return res, ErrInvalid
	}
	var dir string
	if !dry {
		dir, err = os.MkdirTemp("", "marp-")
		if err != nil {
			return res, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		input = filepath.Join(dir, "deck.md")
		if err = os.WriteFile(input, r.deck, 0o600); err != nil {
			return res, err
		}
	}
	if r.css != nil {
		if !dry {
			r.option = filepath.Join(dir, "theme.css")
			if err = os.WriteFile(r.option, r.css, 0o600); err != nil {
				return res, err
			}
		}
		res.Problem, err = checkTheme(ctx, call, program, r.option)
		if err != nil || res.Problem != nil {
			return res, err
		}
	}
	// Inspect Marp's resolved resources before a browser can load them.
	// Dry runs read the source directly and send all output to memory.
	var notes []byte
	notes, res.Problem, err = inspect(ctx, call, program, input, r.verb == "notes")
	if err != nil || res.Problem != nil || dry {
		return res, err
	}
	produce := func(stage string) error {
		if r.verb == "notes" {
			res.Files = 1
			return os.WriteFile(stage, notes, 0o600)
		}
		output := filepath.Join(dir, "slide."+r.ext)
		program.Args = r.arguments(input, output)
		ended, problem := wrap.Exec(ctx, call, program)
		if problem != nil {
			res.Problem = problem
			return errFormat
		}
		if ended.Exit != 0 {
			return errFormat
		}
		res.Files = 1
		if r.verb == "images" {
			res.Files, err = pack(dir, r.ext, stage)
			return err
		}
		b, err := os.ReadFile(output)
		if err != nil {
			return err
		}
		if r.ext == "html" {
			b = localFonts(b)
		}
		return os.WriteFile(stage, b, 0o600)
	}
	res.Bytes, err = dest.Publish(produce, func(src io.Reader) error {
		b, err := io.ReadAll(src)
		if err != nil {
			return err
		}
		return r.validate(b, res.Files)
	})
	return res, err
}

func (r request) arguments(input, output string) []string {
	args := []string{"--no-stdin", "--no-config-file", platform.FileArg(input), "-o", platform.FileArg(output)}
	switch r.verb {
	case "theme":
		args = append(args, "--theme", r.option)
	case "image", "images":
		args = append(args, "--"+r.verb, r.ext)
	case "annotated":
		args = append(args, "--pdf", "--pdf-notes", "--pdf-outlines")
	case "pdf", "pptx":
		args = append(args, "--"+r.verb)
	}
	return args
}

// Marp 4.5.1 exits successfully even when it cannot register a CSS file.
// An empty deck has no theme directive of its own, so only a successful
// override puts data-theme on its slide, including for unnamed CSS.
func checkTheme(ctx context.Context, call provider.Call, program wrap.Program, path string) (*contract.Outcome, error) {
	var buf bytes.Buffer
	program.Stdout = &buf
	program.Args = []string{"--no-stdin", "--no-config-file", os.DevNull, "--theme", platform.FileArg(path), "--template", "bare", "-o", "-"}
	ended, problem := wrap.Exec(ctx, call, program)
	if problem != nil || ended.Exit != 0 {
		return problem, errFormat
	}
	start := bytes.LastIndex(buf.Bytes(), []byte("<body>"))
	if start < 0 {
		return nil, errFormat
	}
	body := buf.Bytes()[start:]
	_, slide, ok := bytes.Cut(body, []byte("<section "))
	tag, _, closed := bytes.Cut(slide, []byte(">"))
	if !ok || !closed {
		return nil, errFormat
	}
	if !bytes.Contains(tag, []byte(` data-theme="`)) {
		return nil, ErrInvalid
	}
	return nil, nil
}
