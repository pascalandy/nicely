// Package client runs atool through sdk/wrap on private paths, and checks each result before its publication.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// listingLimit bounds the text of one listing or of one comparison.
	listingLimit = 64_000_000
	workPattern  = ".ncly-atool-"
)

// Client holds the manifest that declares atool and its helpers.
type Client struct {
	Manifest []byte
	// beside is the folder of the installed atool. Its package manager puts the helpers there too.
	beside string
}

// cleared holds the variables that change what atool, Perl, or a helper does.
var cleared = []string{
	"LANGUAGE", "PAGER", "PERL5OPT", "PERL5LIB", "PERLLIB", "PERL5DB", "POSIXLY_CORRECT", "TAPE", "TAR_OPTIONS", "GZIP",
	"BZIP", "BZIP2", "XZ_OPT", "XZ_DEFAULTS", "LZOP", "ZIPOPT", "UNZIP", "UNZIPOPT", "ZIPINFO", "RAR", "UNRAR",
}

func (c *Client) program(name, input string, args ...string) wrap.Program {
	// HOME holds the settings of atool and of unrar, which no run may read.
	env := map[string]string{"LC_ALL": "C.UTF-8", "HOME": os.DevNull}
	for _, name := range cleared {
		env[name] = ""
	}
	if c.beside != "" {
		env["PATH"] = os.Getenv("PATH") + string(os.PathListSeparator) + c.beside
	}
	return wrap.Program{Name: name, Args: args, Manifest: c.Manifest, Input: input, OutputLimit: listingLimit, Env: env}
}

// Check verifies atool before any other work, and finds the folder where a helper may lie beside it.
func (c *Client) Check(ctx context.Context, call provider.Call) error {
	found, problem := wrap.Check(ctx, call, c.program("atool", ""))
	if problem != nil {
		return &WrapError{*problem}
	}
	if real, err := filepath.EvalSymlinks(found.Path); err == nil {
		c.beside = filepath.Dir(real)
	}
	return nil
}

// helpers verifies the programs that atool starts for this call.
func (c *Client) helpers(ctx context.Context, call provider.Call, names ...string) error {
	for _, name := range names {
		if _, problem := wrap.Check(ctx, call, c.program(name, "")); problem != nil {
			return &WrapError{*problem}
		}
	}
	return nil
}

// run starts atool without any configuration file. A message that no rule knows is a failure, also with exit 0.
func (c *Client) run(ctx context.Context, call provider.Call, input string, stdout io.Writer, args ...string) (string, error) {
	ended, err := c.start(ctx, call, input, stdout, args...)
	if err != nil {
		return "", err
	}
	if messages := unexpected(string(ended.Stderr)); ended.Exit != 0 || messages != "" {
		return "", mapStderr(input, messages)
	}
	return string(ended.Stdout), nil
}

func (c *Client) start(ctx context.Context, call provider.Call, input string, stdout io.Writer, args ...string) (wrap.Ended, error) {
	p := c.program("atool", input, append([]string{"--config=" + os.DevNull, "--option=use_file=0"}, args...)...)
	p.Stdout = stdout
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return ended, &WrapError{*problem}
	}
	return ended, nil
}

// archive is one checked input file.
type archive struct {
	path, abs, stem string
	size            int64
	f               format
}

// open checks an archive path, finds its format, and verifies the helpers that read it.
func (c *Client) open(ctx context.Context, call provider.Call, path, formatName string) (archive, error) {
	a := archive{path: path}
	if err := checkInput(path); err != nil {
		return a, err
	}
	if !utf8.ValidString(path) {
		return a, invalid("name", "the path of an archive must be UTF-8 text")
	}
	var known bool
	if a.stem, a.f, known = splitName(filepath.Base(path)); formatName != "" {
		var err error
		if a.f, err = parseFormat(formatName); err != nil {
			return a, err
		}
	} else if !known {
		return a, fail(CodeUnsupportedFormat, "unsupported_format", path)
	}
	if a.stem == "" {
		return a, invalid("name", "the name of an archive needs text before its extension")
	}
	var err error
	if a.abs, err = absolute(path); err != nil {
		return a, err
	}
	if err := c.helpers(ctx, call, a.f.readers...); err != nil {
		return a, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return a, err
	}
	a.size = info.Size()
	whole, err := marks(path, a.f.name)
	if err == nil && !whole {
		err = fail(CodeInvalidArchive, "invalid_archive", path)
	}
	return a, err
}

// absolute keeps the meaning of a link that is followed by "..". A tar path with a colon needs it, to stay local.
func absolute(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}
	dir, err := os.Getwd()
	return strings.TrimSuffix(dir, "/") + "/" + path, err
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, "file_not_found", path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	return invalid("input", "%s", err)
}

// within runs work from another folder, because atool -x and the names of its members depend on the current one.
func within(dir string, work func() error) error {
	old, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return errors.Join(work(), os.Chdir(old))
}

// workFolder makes a private folder. The caller removes it with removeTree.
func workFolder(parent string) (string, error) {
	dir, err := os.MkdirTemp(platform.FileArg(parent), workPattern)
	if errors.Is(err, fs.ErrPermission) {
		return "", fail(CodePermissionDenied, "permission_denied", parent)
	}
	if err != nil {
		return "", err
	}
	return absolute(dir)
}
