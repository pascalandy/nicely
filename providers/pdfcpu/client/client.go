package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "pdfcpu"
	// outputLimit bounds a listing, such as the form of a long document.
	outputLimit = 64_000_000
)

// Client runs the pdfcpu that New checked, in one private folder that Close removes.
type Client struct {
	ctx  context.Context
	path string
	env  []string
	dir  string
	made int
	// inputs names each file of the user that the call reads. No output may replace one of them.
	inputs []string
	// boxes keeps the pages of each file that pages read, by link. No file changes after its first read.
	boxes map[string][]Page
}

type result struct {
	exit     int
	stdout   []byte
	stderr   string
	password bool
}

// New checks the program, then makes the private folder.
func New(ctx context.Context, call provider.Call, manifest []byte) (*Client, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Manifest: manifest})
	if problem != nil {
		return nil, &OutcomeError{Outcome: *problem}
	}
	dir, err := os.MkdirTemp("", "ncly-pdfcpu-")
	if err != nil {
		return nil, broken(err.Error())
	}
	return &Client{ctx: ctx, path: found.Path, env: runner.Environ(os.Environ(), nil), dir: dir, boxes: map[string][]Page{}}, nil
}

// Close removes the private folder.
func (c *Client) Close() { _ = os.RemoveAll(c.dir) }

// run starts pdfcpu once, without its configuration folder and without the network.
// It goes through sdk/runner, because one command needs several calls of the program that New checked.
func (c *Client) run(args ...string) (result, error) {
	stdout, stderr := runner.Capture{Limit: outputLimit}, runner.Capture{Limit: wrap.OutputLimit}
	args = append([]string{"--conf", "disable", "--offline"}, args...)
	r, err := runner.Run(c.ctx, runner.Program{Path: c.path, Args: args, Env: c.env, Stdout: &stdout, Stderr: &stderr})
	switch {
	case c.ctx.Err() != nil:
		return result{}, &OutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(c.ctx))}}
	case err != nil:
		return result{}, broken(err.Error())
	case stdout.Over():
		return result{}, broken("pdfcpu output over the limit")
	}
	password := slices.ContainsFunc(args, func(arg string) bool { return strings.Contains(arg, "pw-file=") })
	return result{r.Exit, stdout.Bytes(), string(stderr.Bytes()), password}, nil
}

// must runs pdfcpu and maps each exit other than 0. The error names path.
func (c *Client) must(path string, args ...string) (result, error) {
	r, err := c.run(args...)
	if err == nil && r.exit != 0 {
		err = mapFailure(path, r)
	}
	return r, err
}

// folder makes a new empty folder inside the private folder.
func (c *Client) folder() (string, error) {
	c.made++
	dir := filepath.Join(c.dir, strconv.Itoa(c.made))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", broken(err.Error())
	}
	return dir, nil
}

// stage links a file of the user into its own private folder, and returns the link.
// So pdfcpu never reads a name as a flag, a pattern, stdin, or a list with commas.
// The link keeps the base name, because pdfcpu puts it in output names and bookmarks.
func (c *Client) stage(path, ext string) (string, error) {
	if err := checkInput(path); err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		real, err = filepath.Abs(real)
	}
	if err != nil {
		return "", broken(err.Error())
	}
	dir, err := c.folder()
	if err != nil {
		return "", err
	}
	name := strings.ReplaceAll(filepath.Base(path), "*", "_") // pdfcpu expands a star.
	if ext != "" && !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext
	}
	link := filepath.Join(dir, name)
	if err := os.Symlink(real, link); err != nil {
		return "", broken(err.Error())
	}
	c.inputs = append(c.inputs, path)
	return link, nil
}

// Doc is one PDF that pdfcpu can read. Repaired means that pdfcpu fixed its structure in memory.
type Doc struct {
	Path     string
	Info     Info
	Repaired bool
	link     string
	auth     []string
}

// The notes of pdfcpu about damage. It still exits 0 after it skips an object, so the content of a page can be lost.
// Its other skip notes, such as the one about metadata, lose no page content.
var (
	skippedNote  = regexp.MustCompile(`(?m)^pdfcpu skipped: (obj #\d+ reason: |malformed object at |page \d+: corrupt |corrupt page content)`)
	repairedNote = regexp.MustCompile(`(?m)^pdfcpu (repaired|warning): `)
)

// Open checks that pdfcpu reads the whole PDF. It refuses a file with a skipped object.
func (c *Client) Open(path string, auth ...string) (Doc, error) {
	link, err := c.stage(path, ".pdf")
	if err != nil {
		return Doc{}, err
	}
	return c.open(path, link, auth)
}

func (c *Client) open(path, link string, auth []string) (Doc, error) {
	// Both calls only read the file, so they run at the same time. An error of validate comes first.
	var info []Info
	var infoErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		info, infoErr = c.info(path, auth, link)
	}()
	r, err := c.must(path, append(append([]string{"validate"}, auth...), "--", link)...)
	<-done
	if err != nil {
		return Doc{}, err
	}
	if skippedNote.MatchString(r.stderr) {
		return Doc{}, fail(CodeInvalidPDF, path)
	}
	if infoErr != nil {
		return Doc{}, infoErr
	}
	return Doc{Path: path, Info: info[0], Repaired: repairedNote.MatchString(r.stderr), link: link, auth: auth}, nil
}

// Validate checks a PDF against the PDF standard. Strict also refuses common violations.
func (c *Client) Validate(path string, strict bool) (Doc, error) {
	d, err := c.Open(path)
	if err != nil || !strict {
		return d, err
	}
	_, err = c.must(path, "validate", "--mode", "strict", "--", d.link)
	return d, err
}

// Password gives the flags of pdfcpu for one password that can be the owner or the user password.
func Password(file string) ([]string, error) {
	if file == "" {
		return nil, nil
	}
	if err := checkInput(file); err != nil {
		return nil, err
	}
	return []string{"--opw-file=" + file, "--upw-file=" + file}, nil
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, path)
	}
	return usage("input", path)
}
