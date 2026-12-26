// Package client runs wg, checks each key that it gives, and saves the key in a private file.
package client

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "wg"
	// keySize is the length of every WireGuard key, and textSize its length in base64.
	keySize, textSize = 32, 44
	// inputLimit leaves room for blank lines after the key.
	inputLimit = 4096
	timeout    = 30 * time.Second
)

// Client runs wg through sdk/runner, because sdk/wrap gives a program no stdin.
type Client struct{ Manifest []byte }

// Request names the files of one call. Input is empty for a new key.
type Request struct {
	Input, Output string
	DryRun        bool
}

// Result describes the saved key. It never holds the key. Bytes stays 0 in a dry run.
type Result struct {
	Bytes int64
	// Clamped tells whether the input has the fixed bits that genkey sets in a private key.
	Clamped bool
}

// Genkey saves a new private key.
func (c Client) Genkey(ctx context.Context, call provider.Call, r Request) (Result, error) {
	return c.save(ctx, call, "genkey", r, nil, clamped)
}

// Genpsk saves a new preshared key.
func (c Client) Genpsk(ctx context.Context, call provider.Call, r Request) (Result, error) {
	return c.save(ctx, call, "genpsk", r, nil, func(key []byte) bool { return !bytes.Equal(key, make([]byte, keySize)) })
}

// Pubkey saves the public key of the private key in the input, and compares it with a second calculation.
func (c Client) Pubkey(ctx context.Context, call provider.Call, r Request) (Result, error) {
	private, err := readKey(r.Input)
	if err != nil {
		return Result{}, err
	}
	pair, err := ecdh.X25519().NewPrivateKey(private)
	if err != nil {
		return Result{}, err
	}
	stdin := append(base64.StdEncoding.AppendEncode(nil, private), '\n')
	res, err := c.save(ctx, call, "pubkey", r, stdin, func(key []byte) bool { return bytes.Equal(key, pair.PublicKey().Bytes()) })
	res.Clamped = clamped(private)
	return res, err
}

func clamped(key []byte) bool { return key[0]&7 == 0 && key[31]&0xc0 == 0x40 }

func decode(text []byte) ([]byte, bool) {
	key, err := base64.StdEncoding.Strict().DecodeString(string(text))
	return key, err == nil && len(text) == textSize && len(key) == keySize
}

// readKey accepts what wg pubkey accepts: one key, then only white space.
func readKey(path string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, inputError(path, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, inputError(path, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, inputLimit+1))
	if err != nil {
		return nil, &RuntimeError{Reason: "the key file is unreadable"}
	}
	key, ok := decode(bytes.TrimRight(data, " \t\r\n\v\f"))
	if !ok || len(data) > inputLimit {
		return nil, &FileError{Code: CodeInvalidKey, Path: path}
	}
	return key, nil
}

func (c Client) save(ctx context.Context, call provider.Call, verb string, r Request, stdin []byte, valid func([]byte) bool) (Result, error) {
	out := platform.FileOutput{Path: r.Output}
	if err := out.Check(); err != nil {
		return Result{}, outputError(r.Output, err)
	}
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Manifest: c.Manifest})
	if problem != nil {
		return Result{}, &WrapOutcomeError{Outcome: *problem}
	}
	if r.DryRun {
		return Result{}, nil
	}
	line, err := run(ctx, found.Path, verb, r.Input, stdin)
	if err != nil {
		return Result{}, err
	}
	text, ended := bytes.CutSuffix(line, []byte("\n"))
	if key, ok := decode(text); !ended || !ok || !valid(key) {
		return Result{}, &RuntimeError{Reason: "malformed key"}
	}
	size, err := publish(out, line)
	return Result{Bytes: size}, outputError(r.Output, err)
}

// run gives the private key to wg on stdin, never in an argument, which other processes can read.
func run(ctx context.Context, path, verb, input string, stdin []byte) ([]byte, error) {
	stdout, stderr := runner.Capture{Limit: inputLimit}, runner.Capture{Limit: inputLimit}
	p := runner.Program{
		Path: path, Args: []string{verb}, Env: runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"}),
		Stdout: &stdout, Stderr: &stderr, Limit: timeout,
	}
	if stdin != nil {
		p.Stdin = bytes.NewReader(stdin)
	}
	r, err := runner.Run(ctx, p)
	switch {
	case ctx.Err() != nil:
		return nil, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
	case err != nil:
		return nil, &RuntimeError{Reason: "wg did not start"}
	case r.TimedOut:
		return nil, &RuntimeError{Reason: "timeout"}
	case r.Exit != 0:
		return nil, mapFailure(r.Exit, stderr.Bytes(), input)
	case stdout.Over():
		return nil, &RuntimeError{Reason: "output over the limit"}
	}
	return stdout.Bytes(), nil
}

// publish creates the file with mode 600, whatever the umask of the caller is.
func publish(out platform.FileOutput, line []byte) (int64, error) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	return out.Publish(func(stage string) error {
		if err := checkPrivate(stage+".mode", out.Path); err != nil {
			return err
		}
		return os.WriteFile(stage, line, 0o600)
	}, func(r io.Reader) error {
		saved, err := io.ReadAll(r)
		if err == nil && !bytes.Equal(saved, line) {
			err = &RuntimeError{Reason: "the saved key differs"}
		}
		return err
	})
}

// checkPrivate refuses a folder whose default access list, or whose file system, opens a new file to other users.
// Such a folder ignores the umask, so an empty file shows it before the key exists on the disk.
func checkPrivate(probe, output string) error {
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && info.Mode().Perm()&0o077 != 0 {
		return &FileError{Code: CodeOutputNotPrivate, Path: output}
	}
	return err
}
