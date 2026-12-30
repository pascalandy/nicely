// Package client converts private copies of local books with ebook-convert.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/semver"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const calibreMinimum = "9.19.0"

var (
	ErrInput      = errors.New("invalid book")
	ErrOutput     = errors.New("destination conflict")
	ErrOccupied   = errors.New("replacement needs confirmation")
	errConversion = errors.New("conversion failed")
)

// Request fixes both formats independently of user-controlled paths.
type Request struct {
	Input, Output, From, To string
	Force, DryRun           bool
}

// Result describes the checked conversion or a prerequisite failure.
type Result struct {
	Bytes            int64
	Overwrite        bool
	Problem          *contract.Outcome
	Articles         int
	LinksNeutralized int
}

// Convert checks both paths, converts privately and publishes only a checked book.
func (r Request) Convert(ctx context.Context, call provider.Call, manifest []byte) (Result, error) {
	var res Result
	p := wrap.Program{Name: "ebook-convert", Manifest: manifest}
	ext := strings.ToLower(filepath.Ext(r.Input))
	validSource := ext == "."+r.From || (r.From == "rss" && ext == ".xml")
	if !validSource || !strings.EqualFold(filepath.Ext(r.Output), "."+r.To) ||
		platform.CheckRegularInput(r.Input) != nil || platform.CheckDistinctPaths(r.Input, r.Output) != nil {
		return res, ErrInput
	}
	dst := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := dst.Check(); err != nil {
		if errors.Is(err, os.ErrExist) {
			return res, ErrOccupied
		}
		return res, ErrInput
	}
	was, _ := os.Lstat(r.Output)
	res.Overwrite = was != nil
	dir, err := os.MkdirTemp("", "ncly-calibre-")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dir, err = filepath.Abs(dir)
	if err != nil {
		return res, err
	}
	src, out := filepath.Join(dir, filepath.Base(r.Input)), filepath.Join(dir, "result."+r.To)
	var feed news
	if r.From == "rss" {
		feed, err = readNews(r.Input)
		if err != nil {
			return res, ErrInput
		}
		src = filepath.Join(dir, "local.recipe")
		if err = feed.stage(dir, src); err != nil {
			return res, err
		}
		res.Articles, res.LinksNeutralized = len(feed.Items), feed.Links
	} else {
		book, err := readBook(r.Input, r.From)
		if err != nil {
			return res, ErrInput
		}
		if err = os.WriteFile(src, book, 0o600); err != nil {
			return res, err
		}
	}
	p.Args = []string{src, out}
	switch r.From {
	case "pdf":
		// Automatic header detection discards repetitive lines at page boundaries.
		p.Args = append(p.Args, "--pdf-header-skip", "0", "--pdf-footer-skip", "0")
	case "rss":
		// Keep each article in one flow, even without paragraph boundaries.
		p.Args = append(p.Args, "--flow-size", "0", "--keep-ligatures")
	}
	p.Env = environment(dir)
	p.Input = r.Input
	p.DiscardStdout = true
	var result []byte
	produce := func(stage string) error {
		ended, problem := launch(ctx, call, p)
		res.Problem = problem
		if problem != nil || ended.Exit != 0 {
			return errConversion
		}
		result, err = readBook(out, r.To)
		if err != nil {
			return errConversion
		}
		if r.To == "epub" {
			result, err = cleanTitles(result, dir)
			if err != nil {
				return errConversion
			}
		}
		if r.From == "rss" && !feed.matches(result) {
			return errConversion
		}
		return os.WriteFile(stage, result, 0o600)
	}
	if r.DryRun {
		err = produce(filepath.Join(dir, "preview"))
		return res, err
	}
	res.Bytes, err = dst.PublishContext(ctx, produce, func(file io.Reader) error {
		data, err := io.ReadAll(io.LimitReader(file, int64(len(result))+1))
		if err != nil || !bytes.Equal(data, result) {
			return errConversion
		}
		return nil
	})
	if errors.Is(err, os.ErrExist) {
		return res, ErrOccupied
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return res, ErrOutput
	}
	return res, err
}

func environment(dir string) map[string]string {
	return map[string]string{
		"HOME": dir, "TMPDIR": dir, "XDG_CONFIG_HOME": dir, "XDG_CACHE_HOME": dir, "XDG_DATA_HOME": dir,
		"CALIBRE_CONFIG_DIRECTORY": filepath.Join(dir, "config"), "CALIBRE_TEMP_DIR": dir,
		"CALIBRE_CACHE_DIRECTORY": filepath.Join(dir, "cache"), "QT_QPA_PLATFORM": "offscreen",
		"PYTHONPATH": "", "PYTHONHOME": "", "CALIBRE_DEVELOP_FROM": "", "LC_ALL": "C.UTF-8",
	}
}

// Recipes reads names only. Never pass a listed recipe to the conversion engine.
func Recipes(ctx context.Context, call provider.Call, manifest []byte) ([]string, *contract.Outcome, error) {
	p := wrap.Program{Name: "ebook-convert", Manifest: manifest}
	dir, err := os.MkdirTemp("", "ncly-calibre-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	p.Env = environment(dir)
	p.Args = []string{"--list-recipes"}
	ended, problem := launch(ctx, call, p)
	if problem != nil {
		return nil, problem, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(ended.Stdout), "\n"), "\n")
	if ended.Exit != 0 || len(lines) < 3 || lines[0] != "Available recipes:" || lines[len(lines)-1] != strconv.Itoa(len(lines)-2)+" recipes available" {
		return nil, nil, errConversion
	}
	names := lines[1 : len(lines)-1]
	for i, line := range names {
		name, ok := strings.CutPrefix(line, "\t")
		if !ok || strings.TrimSpace(name) == "" || !utf8.ValidString(name) {
			return nil, nil, errConversion
		}
		names[i] = name
	}
	return names, nil, nil
}

// launch runs the Arch script through uv so its python3 interpreter is available
// in the restricted provider environment. The calibre path is still discovered
// and checked by the SDK, while its version is verified by the actual launcher.
func launch(ctx context.Context, call provider.Call, p wrap.Program) (wrap.Ended, *contract.Outcome) {
	found, problem := wrap.Check(ctx, call, p)
	if problem != nil {
		return wrap.Ended{}, problem
	}
	base := []string{"run", "--offline", "--no-cache", "--no-project", "--no-config", "--no-env-file", "--no-python-downloads", "--python", "/usr/bin/python3", "--", "python", found.Path}
	probe := p
	probe.Name, probe.DiscardStdout, probe.Timeout = "uv", false, wrap.ProbeLimit
	probe.Args = append(base, "--version")
	ended, problem := wrap.Exec(ctx, call, probe)
	if problem != nil && (problem.Signal != 0 || len(problem.Errors) > 0 && problem.Errors[0].Code == contract.PrereqMissing) {
		return ended, problem
	}
	line, _, _ := strings.Cut(string(ended.Stdout), "\n")
	version, prefix := strings.CutPrefix(line, "ebook-convert (calibre ")
	version, suffix := strings.CutSuffix(version, ")")
	if problem != nil || ended.Exit != 0 || !prefix || !suffix || strings.ContainsAny(version, "+-") || semver.Canonical("v"+version) != "v"+version || semver.Compare("v"+version, "v"+calibreMinimum) < 0 {
		out := provider.Fail(call, contract.PrereqMissing, "calibre.error.prerequisite", "calibre.hint.prerequisite", nil)
		return wrap.Ended{}, &out
	}
	p.Name, p.Args = "uv", append(base, p.Args...)
	return wrap.Exec(ctx, call, p)
}
