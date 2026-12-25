// Package client runs ouch through sdk/wrap on private paths, and checks each result before its publication.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// DefaultMaxBytes bounds the decoded size of one archive when the caller sets no bound.
	DefaultMaxBytes = 10_000_000_000
	// listingLimit bounds the text of one listing.
	listingLimit = 64_000_000
	// passwordLimit bounds a password file.
	passwordLimit = 4096
	workPattern   = ".ncly-ouch-"
)

// Client holds the manifest that declares ouch.
type Client struct{ Manifest []byte }

// Reading holds the options that each command on an archive shares.
type Reading struct {
	Format       string
	PasswordFile string
	MaxBytes     int64
	password     string
}

func (c Client) program(input string, r Reading, args ...string) wrap.Program {
	limit := ""
	if r.MaxBytes > 0 {
		limit = strconv.FormatInt(r.MaxBytes, 10)
	}
	// An empty value removes the variable, so no option of the caller's shell reaches ouch.
	return wrap.Program{
		Name: "ouch", Args: args, Manifest: c.Manifest, Input: input, OutputLimit: listingLimit,
		Env: map[string]string{
			"LC_ALL": "C", "ACCESSIBLE": "", "OUCH_PASSWORD": r.password, "OUCH_MAX_DECOMPRESSED_BYTES": limit,
		},
	}
}

// Check verifies ouch before any other work.
func (c Client) Check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", Reading{})); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

func (c Client) run(ctx context.Context, call provider.Call, input string, r Reading, args ...string) (string, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, r, args...))
	if problem != nil {
		return "", &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return "", mapStderr(input, r.password != "", ended.Stderr)
	}
	return string(ended.Stdout), nil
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

// prepare checks the options before any work, and reads the password.
func (r *Reading) prepare() error {
	if r.MaxBytes < 0 {
		return invalid("max_bytes", "--max-bytes must be 1 or more")
	}
	if r.MaxBytes == 0 {
		r.MaxBytes = DefaultMaxBytes
	}
	if r.PasswordFile == "" {
		return nil
	}
	if err := checkInput(r.PasswordFile); err != nil {
		return err
	}
	f, err := os.Open(r.PasswordFile)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, passwordLimit+1))
	if err != nil {
		return err
	}
	text := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if text == "" || len(data) > passwordLimit || !utf8.ValidString(text) || strings.ContainsAny(text, "\n\r\x00") {
		return invalid("password_file", "the password file must hold one line of UTF-8 text")
	}
	r.password = text
	return nil
}

// archive checks one archive path and finds its format. Stem is its name without the extensions.
func (r Reading) archive(path string) (stem string, f format, err error) {
	if err := checkInput(path); err != nil {
		return "", f, err
	}
	stem, f = splitName(path[strings.LastIndexByte(path, '/')+1:])
	if r.Format != "" {
		f, err = parseFormat(r.Format)
	} else if f.empty() {
		err = fail(CodeUnknownFormat, "unknown_format", path)
	}
	if stem == "" || stem == "." || stem == ".." {
		stem = "output"
	}
	return stem, f, err
}

// workFolder makes a private folder. The caller removes it with removeTree.
func workFolder(parent string) (string, error) {
	dir, err := os.MkdirTemp(platform.FileArg(parent), workPattern)
	if errors.Is(err, fs.ErrPermission) {
		return "", fail(CodePermissionDenied, "permission_denied", parent)
	}
	return dir, err
}
