// Package client runs openvpn behind typed requests, results, and errors.
package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const timeout = time.Minute

// Client runs openvpn through sdk/wrap.
type Client struct{ Manifest []byte }

// KeyRequest describes one new key file. ServerKey and Metadata belong to a client key.
type KeyRequest struct {
	Output    string
	ServerKey string
	Metadata  Metadata
	DryRun    bool
}

// KeyResult reports a new key file, or the plan of one. It never holds the key.
type KeyResult struct {
	Bits         int
	BytesWritten int64
}

func (c Client) program(args []string, input string) wrap.Program {
	return wrap.Program{
		Name: "openvpn", Args: args, Env: map[string]string{"LC_ALL": "C"},
		Timeout: timeout, Manifest: c.Manifest, Input: input,
	}
}

func (c Client) ready(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil, "")); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) run(ctx context.Context, call provider.Call, input string, args ...string) ([]byte, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(args, input))
	if problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return nil, mapFailure(ended.Exit, ended.Stdout, ended.Stderr, input)
	}
	return ended.Stdout, nil
}

// SharedKey makes the static key that --tls-crypt, --tls-auth, and --secret read.
func (c Client) SharedKey(ctx context.Context, call provider.Call, req KeyRequest) (KeyResult, error) {
	return c.generate(ctx, call, req, staticKeySize, checkStaticKey, func(stage string) []string {
		return []string{"--genkey", "secret", stage}
	})
}

// ServerKey makes the key with which a server wraps its client keys.
func (c Client) ServerKey(ctx context.Context, call provider.Call, req KeyRequest) (KeyResult, error) {
	return c.generate(ctx, call, req, pemKeySize, checkPEMKey(serverKeyName), func(stage string) []string {
		return []string{"--genkey", "tls-crypt-v2-server", stage}
	})
}

// TokenKey makes the key with which a server signs its authentication tokens.
func (c Client) TokenKey(ctx context.Context, call provider.Call, req KeyRequest) (KeyResult, error) {
	return c.generate(ctx, call, req, pemKeySize, checkPEMKey(tokenKeyName), func(stage string) []string {
		return []string{"--genkey", "auth-token", stage}
	})
}

// ClientKey makes a client key and wraps it with a server key.
func (c Client) ClientKey(ctx context.Context, call provider.Call, req KeyRequest) (KeyResult, error) {
	if err := req.Metadata.check(); err != nil {
		return KeyResult{}, err
	}
	server, err := readServerKey(req.ServerKey)
	if err != nil {
		return KeyResult{}, err
	}
	return c.generate(ctx, call, req, staticKeySize, checkClientKey(server, req.Metadata), func(stage string) []string {
		args := []string{"--tls-crypt-v2", platform.FileArg(req.ServerKey), "--genkey", "tls-crypt-v2-client", stage}
		return append(args, req.Metadata.args()...)
	})
}

// generate lets openvpn write in a private folder, reads the key back, and publishes it under a free name.
// openvpn alone would overwrite the file of that name without a question.
func (c Client) generate(ctx context.Context, call provider.Call, req KeyRequest, size int, check func([]byte) error, args func(string) []string) (KeyResult, error) {
	if err := c.ready(ctx, call); err != nil {
		return KeyResult{}, err
	}
	out := platform.FileOutput{Path: req.Output}
	if err := out.Check(); err != nil {
		return KeyResult{}, outputError(req.Output, err)
	}
	result := KeyResult{Bits: size * 8}
	if req.DryRun {
		return result, nil
	}
	input := req.ServerKey
	if input == "" {
		input = req.Output
	}
	// The new file takes its mode from the umask of the process, and a key is only for its owner.
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	written, err := out.Publish(
		func(stage string) error {
			// filepath.Dir would clean a link before "..", so only the name goes.
			if err := checkPrivate(strings.TrimSuffix(stage, filepath.Base(stage))+"mode", req.Output); err != nil {
				return err
			}
			_, err := c.run(ctx, call, input, args(stage)...)
			return err
		},
		func(r io.Reader) error {
			data, err := io.ReadAll(r)
			if err != nil {
				return &RuntimeError{Reason: "the new key is unreadable"}
			}
			return check(data)
		},
	)
	if err != nil {
		return KeyResult{}, publishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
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
