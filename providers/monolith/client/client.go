// Package client runs monolith through sdk/wrap, and reads each output page whole before its publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "monolith"
	// limit ends a run on a page that never finishes, such as one with a damaged srcset.
	limit = 2 * time.Minute
	// logSize holds one line per asset, so a page can name about a million files.
	logSize = 100_000_000
)

// Client holds the manifest that declares monolith.
type Client struct{ Manifest []byte }

// Options holds what the page leaves out.
type Options struct {
	NoAudio, NoCSS, NoFrames, NoFonts, NoImages, NoJS, NoVideo bool
	Isolate, AllowMissing                                      bool
}

// Request describes one page to save.
type Request struct {
	Options
	Input, Output string
	DryRun, Force bool
}

// Result describes the published page, or the plan of a dry run.
type Result struct {
	Contents
	// Files counts the local files that the page took in, and Outside those from outside the folder of the page.
	Files, Outside int
	// Missing counts the local files that monolith did not find.
	Missing  int
	Bytes    int64
	Replaces bool
}

func (o Options) args() []string {
	// The false domain keeps every remote asset out, without a request.
	args := []string{"--domain=blocked.invalid", "--output=-"}
	for _, f := range []struct {
		on   bool
		name string
	}{
		{o.NoAudio, "--no-audio"},
		{o.NoCSS, "--no-css"},
		{o.NoFrames, "--no-frames"},
		{o.NoFonts, "--no-fonts"},
		{o.NoImages, "--no-images"},
		{o.NoJS, "--no-js"},
		{o.NoVideo, "--no-video"},
		{o.Isolate, "--isolate"},
	} {
		if f.on {
			args = append(args, f.name)
		}
	}
	return args
}

// policy is the rule that monolith writes for browsers, as sources/monolith-assets.txt shows.
func (o Options) policy() string {
	var rules []string
	for _, f := range []struct {
		on   bool
		rule string
	}{
		{o.Isolate, "default-src 'unsafe-eval' 'unsafe-inline' data:;"},
		{o.NoCSS, "style-src 'none';"},
		{o.NoFonts, "font-src 'none';"},
		{o.NoFrames, "frame-src 'none'; child-src 'none';"},
		{o.NoJS, "script-src 'none';"},
		{o.NoImages, "img-src data:;"},
	} {
		if f.on {
			rules = append(rules, f.rule)
		}
	}
	return strings.Join(rules, " ")
}

// local keeps monolith from reading a relative path as an option or as a URL.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

// otherCharset finds the encodings that monolith reads wrongly, or that hide the marks of HTML.
var otherCharset = regexp.MustCompile(`(?i)<meta[^>]*charset\s*=\s*["']?\s*(utf-?16|unicode|csunicode|ucs-2|iso-10646|iso-2022)`)

// prepare checks the call, and returns the bytes of the page.
func (r Request) prepare() ([]byte, error) {
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return nil, invalid("input", "%s", err)
	}
	if !utf8.ValidString(r.Input) {
		return nil, invalid("input", "the path is not UTF-8")
	}
	if !slices.Contains([]string{".html", ".htm", ".xhtml"}, strings.ToLower(filepath.Ext(r.Input))) {
		return nil, invalid("page", "the input has no extension of a web page")
	}
	if !slices.Contains([]string{".html", ".htm"}, strings.ToLower(filepath.Ext(r.Output))) {
		return nil, invalid("extension", "the output has no extension of an HTML file")
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return nil, invalid("output", "%s", err)
	}
	var exists *OverwriteRequiredError
	if err := mapOutput(r.Output, r.output().Check()); errors.As(err, &exists) {
		return nil, err
	} else if err != nil {
		return nil, invalid("output", "%s", err)
	}
	page, err := os.ReadFile(r.Input)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(page, 0) >= 0 || otherCharset.Match(page) {
		return nil, &PageError{r.Input, "charset"}
	}
	if cut(page) {
		return nil, &PageError{r.Input, "cut"}
	}
	return page, nil
}

// inputPath decodes a local file URL once, before any path or overwrite checks.
// A single slash in file:/name still names a relative path under the directory file:.
func inputPath(raw string) (string, error) {
	scheme, _, uri := strings.Cut(raw, "://")
	if !uri || strings.Contains(scheme, "/") {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(scheme, "file") || u.User != nil ||
		(u.Host != "" && !strings.EqualFold(u.Host, "localhost")) ||
		!filepath.IsAbs(u.Path) || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(raw, "?#") || strings.ContainsAny(u.Path, "\\\x00") {
		return "", invalid("url", "expected a local file URL without a remote authority, query or fragment")
	}
	return u.Path, nil
}

// Save makes one page. A dry run makes and checks the same page in a private temporary folder.
func (c Client) Save(ctx context.Context, call provider.Call, r Request) (Result, error) {
	input, err := inputPath(r.Input)
	if err != nil {
		return Result{}, err
	}
	r.Input = input
	page, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Manifest: c.Manifest}); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	var res Result
	if _, err := os.Lstat(r.Output); err == nil {
		res.Replaces = true
	}
	var log runLog
	produce := func(stage string) error {
		if r.NoFonts {
			if err := c.checkFonts(ctx, call, r, stage+".full"); err != nil {
				return err
			}
		}
		log, err = c.run(ctx, call, r.Input, r.args(), stage)
		if err != nil {
			return err
		}
		return r.checkFiles(log)
	}
	verify := func(file io.Reader) error {
		raw, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		res.Files, res.Missing, res.Outside = len(log.files), len(log.missing), log.outside()
		if res.Contents, err = r.verify(raw, page, log); err != nil {
			return err
		}
		if lost := res.Missing + res.Left; lost > 0 && !r.AllowMissing {
			return &MissingError{lost, log.firstMissing(res.firstLeft)}
		}
		return nil
	}
	if r.DryRun {
		return res, rehearse(produce, verify)
	}
	res.Bytes, err = r.output().Publish(produce, verify)
	return res, mapOutput(r.Output, err)
}

func rehearse(produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-monolith-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "result.html")
	if err := produce(stage); err != nil {
		return err
	}
	file, err := os.Open(stage)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return verify(file)
}

// run streams the page to the stage file, because monolith changes some characters of an output path.
func (c Client) run(ctx context.Context, call provider.Call, input string, args []string, stage string) (runLog, error) {
	private, err := filepath.Abs(filepath.Dir(stage))
	if err != nil {
		return runLog{}, err
	}
	ended, problem, err := wrap.StreamFile(ctx, call, wrap.Program{
		Name: program, Args: append(args, "--", local(input)), Manifest: c.Manifest, Timeout: limit, OutputLimit: logSize,
		// monolith makes a temporary file, and no proxy may see a request.
		Env: map[string]string{"TMPDIR": private, "RUST_BACKTRACE": "0", "HTTP_PROXY": "", "http_proxy": "", "HTTPS_PROXY": "", "https_proxy": "", "ALL_PROXY": "", "all_proxy": ""},
	}, stage)
	switch {
	case problem != nil:
		return runLog{}, &WrapError{*problem}
	case err != nil:
		return runLog{}, err
	case ended.Exit != 0:
		return runLog{}, mapStderr(input, ended.Stderr)
	}
	return readLog(ended.Stderr), nil
}

// checkFonts refuses a page that loses a style rule with --no-fonts, which only a run with the fonts shows.
func (c Client) checkFonts(ctx context.Context, call provider.Call, r Request, stage string) error {
	r.NoFonts = false
	if _, err := c.run(ctx, call, r.Input, r.args(), stage); err != nil {
		return err
	}
	raw, err := os.ReadFile(stage)
	if err != nil {
		return err
	}
	var full Contents
	full.page(raw, nil)
	if full.dropsRule {
		return invalid("fonts", "--no-fonts would drop a style rule of this page")
	}
	return nil
}

// checkFiles protects the assets from the output.
func (r Request) checkFiles(log runLog) error {
	for path := range log.files {
		if err := platform.CheckDistinctPaths(path, r.Output); err != nil {
			return invalid("output", "the page uses the output file")
		}
	}
	return nil
}

var savedMark = regexp.MustCompile(`^<!-- Saved from local source at \S+ using monolith v\S+ -->\n`)

// verify reads the output whole. monolith copies a file that is no HTML without a change and with exit 0.
func (r Request) verify(raw, page []byte, log runLog) (Contents, error) {
	var c Contents
	if !savedMark.Match(raw) {
		if bytes.Equal(bytes.TrimSuffix(raw, []byte("\n")), bytes.TrimSuffix(page, []byte("\n"))) {
			return c, &PageError{r.Input, "html"}
		}
		return c, errors.New("monolith wrote no page")
	}
	var err error
	if c.suspects, err = suspects(log.files); err != nil {
		return c, err
	}
	c.page(raw, log.missing)
	if c.broken != "" {
		return c, &PageError{c.broken, "script"}
	}
	if !c.closed || !bytes.HasSuffix(raw, []byte("\n")) {
		return c, errors.New("the page is cut")
	}
	if want := r.policy(); want != "" && c.policy != want {
		return c, fmt.Errorf("the page has the policy %q", c.policy)
	}
	if !utf8.Valid(page) && bytes.Contains(raw, []byte("\uFFFD")) {
		return c, &PageError{r.Input, "charset"}
	}
	return c, nil
}
