package client

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type inputs struct {
	path    string
	files   []string
	text    string
	hasText bool
}

func inputError(call provider.Call, path string, err error) *contract.Outcome {
	if errors.Is(err, fs.ErrNotExist) {
		return invalid(call, "missing", path)
	}
	return invalid(call, "unreadable", path)
}

func (b budget) prepare(ctx context.Context, call provider.Call, mode string) (inputs, *contract.Outcome) {
	var in inputs
	if _, problem := b.remaining(ctx, call, call.Path); problem != nil {
		return in, problem
	}
	if mode == "languages" {
		return in, nil
	}
	if len(call.Args) != 1 {
		return in, invalid(call, "missing", call.Path)
	}
	in.path = call.Args[0]
	if mode == "tree" {
		// Keep the original root verbatim: cleaning link/.. changes its meaning.
		var stopped *contract.Outcome
		err := fs.WalkDir(os.DirFS(in.path), ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if _, stopped = b.remaining(ctx, call, in.path); stopped != nil {
				return fs.SkipAll
			}
			if name == "." && !d.IsDir() {
				return fs.ErrInvalid
			}
			if d.Type().IsRegular() {
				in.files = append(in.files, in.path+"/"+name)
			}
			return nil
		})
		if stopped != nil {
			return in, stopped
		}
		if err != nil {
			return in, inputError(call, in.path, err)
		}
	} else {
		in.files = []string{in.path}
	}
	for _, path := range in.files {
		if _, problem := b.remaining(ctx, call, path); problem != nil {
			return in, problem
		}
		if err := platform.CheckRegularInput(path); err != nil {
			return in, inputError(call, path, err)
		}
		data, err := os.ReadFile(path)
		if _, problem := b.remaining(ctx, call, path); problem != nil {
			return in, problem
		}
		if err != nil {
			return in, inputError(call, path, err)
		}
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return in, invalid(call, "encoding", path)
		}
		if len(bytes.TrimSpace(data)) > 0 {
			in.hasText = true
		}
		switch mode {
		case "lines":
			in.text = strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
		case "bitext":
			for row := range bytes.Lines(data) {
				if _, problem := b.remaining(ctx, call, path); problem != nil {
					return in, problem
				}
				left, right, ok := bytes.Cut(row, []byte("\t"))
				if !ok || len(bytes.TrimSpace(left)) == 0 || len(bytes.TrimSpace(right)) == 0 || bytes.IndexByte(right, '\t') >= 0 {
					return in, invalid(call, "pair", path)
				}
			}
			if len(data) == 0 {
				return in, invalid(call, "pair", path)
			}
		}
	}
	return in, nil
}

func limit(call provider.Call, path string) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "languagetool.batch", "languagetool.split", map[string]any{"Input": provider.Display(path)})
	return &out
}

var lineHeader = regexp.MustCompile(`(?m)^([0-9]+[.]\) Line )[0-9]+(, column [0-9]+, Rule ID:)`)

func (in inputs) batch(ctx context.Context, b budget, call provider.Call, p wrap.Program, mode string) (result Result, failure *contract.Outcome) {
	if _, problem := b.remaining(ctx, call, in.path); problem != nil {
		return Result{}, problem
	}
	var report strings.Builder
	var total int
	ran := false
	add := func(path string, line int) *contract.Outcome {
		r, problem := b.run(ctx, call, p, mode, path, in.hasText)
		if problem != nil {
			return problem
		}
		if mode == "tree" {
			report.WriteString(strconv.Quote(path) + "\n")
		} else {
			r.Report = lineHeader.ReplaceAllString(r.Report, "${1}"+strconv.Itoa(line)+"${2}")
		}
		ran = true
		total += r.Count
		report.WriteString(r.Report)
		if report.Len() > outputLimit {
			return limit(call, in.path)
		}
		return nil
	}
	if mode == "tree" {
		for _, file := range in.files {
			p.Input = file
			if problem := add(file, 0); problem != nil {
				return Result{}, problem
			}
		}
	} else {
		// LanguageTool 6.8 combines adjacent lines even with --line-by-line.
		dir, err := os.MkdirTemp("", "ncly-lines-")
		if err != nil {
			return Result{}, temporary(call, in.path)
		}
		defer func() {
			if err := os.RemoveAll(dir); err != nil && failure == nil {
				result, failure = Result{}, temporary(call, in.path)
			}
		}()
		path := dir + "/line.txt"
		n := 0
		for line := range strings.Lines(in.text) {
			n++
			if _, problem := b.remaining(ctx, call, in.path); problem != nil {
				return Result{}, problem
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
				return Result{}, temporary(call, in.path)
			}
			if problem := add(path, n); problem != nil {
				return Result{}, problem
			}
		}
	}
	if !ran {
		left, problem := b.remaining(ctx, call, in.path)
		if problem != nil {
			return Result{}, problem
		}
		p.Timeout = left
		if _, problem := wrap.Check(ctx, call, p); problem != nil {
			return Result{}, problem
		}
	}
	return Result{Report: report.String(), Count: total}, nil
}

func temporary(call provider.Call, path string) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "languagetool.temp", "languagetool.tempHint", map[string]any{"Input": provider.Display(path)})
	return &out
}
