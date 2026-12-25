// Package client runs mediainfo through sdk/wrap, keeps it off the network, and checks each output.
package client

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "mediainfo"
	// captureLimit bounds what the client keeps in memory, such as a cover image in base64.
	captureLimit = 128 << 20
	// referenceWindow is the part of each end of a file that the search for remote addresses reads.
	referenceWindow = 32 << 20
)

// offline stops each address that a playlist names, because curl does not know the scheme of the proxy.
var offline = map[string]string{
	"LC_ALL": "C", "NO_PROXY": "", "no_proxy": "",
	"ALL_PROXY": "blocked://x", "all_proxy": "blocked://x", "http_proxy": "blocked://x",
	"HTTPS_PROXY": "blocked://x", "https_proxy": "blocked://x", "FTP_PROXY": "blocked://x", "ftp_proxy": "blocked://x",
}

// Client holds the manifest that declares mediainfo.
type Client struct{ Manifest []byte }

func (c Client) program(input string, args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Input: input, Env: maps.Clone(offline), OutputLimit: captureLimit}
}

// capture gives the stdout of one call on a file, and the number of addresses that it could not open.
func (c Client) capture(ctx context.Context, call provider.Call, input string, options ...string) ([]byte, int, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, fileArgs(input, options)...))
	if problem != nil {
		return nil, 0, &WrapError{*problem}
	}
	return ended.Stdout, blockedReferences(ended.Stderr), mapExit(ended)
}

// stream saves the stdout of one call on a file at stage.
func (c Client) stream(ctx context.Context, call provider.Call, input, stage string, options ...string) error {
	ended, problem, err := wrap.StreamFile(ctx, call, c.program(input, fileArgs(input, options)...), stage)
	if problem != nil {
		return &WrapError{*problem}
	}
	if err != nil {
		return err
	}
	return mapExit(ended)
}

// fileArgs keeps mediainfo from reading a numbered image as the start of a sequence.
func fileArgs(input string, options []string) []string {
	return append(append([]string{"--File_TestContinuousFileNames=0"}, options...), platform.FileArg(input))
}

// open checks the input and the program, before the first call that reads the input.
func (c Client) open(ctx context.Context, call provider.Call, input string) error {
	if err := checkInput(input); err != nil {
		return err
	}
	if err := c.check(ctx, call); err != nil {
		return err
	}
	return checkReferences(input)
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("")); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

func checkInput(path string) error {
	// mediainfo reads such a path as an address, also after ./ or a folder.
	if strings.Contains(path, "://") {
		return invalid("local", "the input is an address, not a local file")
	}
	if err := platform.CheckRegularInput(path); err != nil {
		return invalid("input", "%s", err)
	}
	return nil
}

// mms finds the addresses that no proxy variable stops.
var mms = regexp.MustCompile(`(?i)mms[a-z]?://`)

func checkReferences(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	parts := []*io.SectionReader{io.NewSectionReader(f, 0, 2*referenceWindow)}
	if info.Size() > 2*referenceWindow {
		parts = []*io.SectionReader{
			io.NewSectionReader(f, 0, referenceWindow),
			io.NewSectionReader(f, info.Size()-referenceWindow, referenceWindow),
		}
	}
	for _, part := range parts {
		found, err := hasRemote(part)
		if err != nil {
			return err
		}
		if found {
			return &RemoteError{path}
		}
	}
	return nil
}

// hasRemote drops each NUL byte, so an address in UTF-16 reads as one in ASCII.
func hasRemote(r io.Reader) (bool, error) {
	const overlap = 8
	buf, kept := make([]byte, 1<<20), []byte{}
	for {
		n, err := r.Read(buf)
		for _, b := range buf[:n] {
			if b != 0 {
				kept = append(kept, b)
			}
		}
		if mms.Match(kept) {
			return true, nil
		}
		kept = append([]byte{}, kept[max(0, len(kept)-overlap):]...)
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
}
