package client

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs FLAC 1.5.0 operations through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// TestResult reports FLAC integrity verification.
type TestResult struct {
	Input string
	Valid bool
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name:     "flac",
		Args:     args,
		Env:      map[string]string{"LC_ALL": "C"},
		Manifest: c.Manifest,
		Input:    input,
	}
}

func (c Client) checkPrereq(ctx context.Context, call provider.Call) error {
	_, problem := wrap.Check(ctx, call, c.program("", nil))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) execProgram(ctx context.Context, call provider.Call, input string, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return &FileNotFoundError{Path: path}
		case errors.Is(err, fs.ErrPermission):
			return &PermissionDeniedError{Path: path}
		case errors.Is(err, fs.ErrInvalid):
			return &UsageError{HintKey: "input", MsgKey: "input_not_regular", Detail: err.Error()}
		default:
			return &UsageError{HintKey: "input", Detail: err.Error(), Outside: err}
		}
	}
	return nil
}

func checkWriteTarget(input, output string, force bool) (platform.FileOutput, bool, error) {
	if err := checkInput(input); err != nil {
		return platform.FileOutput{}, false, err
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", MsgKey: "same_path", Detail: err.Error()}
	}
	out := platform.FileOutput{Path: output, Replace: force}
	if err := out.Check(); err != nil {
		return platform.FileOutput{}, false, mapCheckOutputError(output, err)
	}
	_, statErr := os.Lstat(output)
	return out, statErr == nil && force, nil
}

func mapCheckOutputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	case errors.Is(err, fs.ErrNotExist):
		return &UsageError{HintKey: "output", MsgKey: "output_parent_missing", Detail: err.Error()}
	case errors.Is(err, fs.ErrInvalid):
		return &UsageError{HintKey: "output", MsgKey: "output_invalid", Detail: err.Error()}
	default:
		return &UsageError{HintKey: "output", Detail: err.Error(), Outside: err}
	}
}

func mapPublishError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return &RuntimeError{Err: err}
	}
}

func copyWithPatchedSamples(input string, samples uint64) (string, error) {
	src, err := os.Open(input)
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }()
	tmp, err := os.CreateTemp("", "ncly-flac-patched-*.flac")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	var hdr [42]byte
	if _, err := io.ReadFull(src, hdr[:]); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	hdr[8+13] = (hdr[8+13] & 0xf0) | byte((samples>>32)&0x0f)
	binary.BigEndian.PutUint32(hdr[8+14:8+18], uint32(samples&0xffffffff))
	if _, err := tmp.Write(hdr[:]); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

// resolveStreamInfo returns complete STREAMINFO (including TotalSamples and non-zero MD5),
// analyzing unknown-length streams and re-encoding zero-MD5 inputs into scratch files as needed.
func (c Client) resolveStreamInfo(ctx context.Context, call provider.Call, input string) (StreamInfo, error) {
	si, err := ParseStreamInfo(input)
	if err != nil {
		return StreamInfo{}, &RuntimeError{Err: err}
	}
	if si.TotalSamples > 0 && si.MD5 != zeroMD5 {
		return si, nil
	}
	reencInput := input
	if si.TotalSamples == 0 {
		tmp, tmpErr := os.CreateTemp("", "ncly-flac-ana-*.txt")
		if tmpErr != nil {
			return StreamInfo{}, &RuntimeError{Err: tmpErr}
		}
		tmpPath := tmp.Name()
		_ = tmp.Close()
		defer func() { _ = os.Remove(tmpPath) }()
		res, execErr := c.execProgram(ctx, call, input, []string{
			"--silent", "--force", "-a",
			"-o", platform.FileArg(tmpPath),
			"--", platform.FileArg(input),
		})
		if execErr != nil {
			return StreamInfo{}, execErr
		}
		if res.Exit != 0 {
			return StreamInfo{}, mapStderr(input, res.Stderr)
		}
		samples, anaErr := VerifyAnalysisReport(tmpPath, si)
		if anaErr != nil {
			return StreamInfo{}, &RuntimeError{Err: anaErr}
		}
		bytesPerSample := uint64((si.BitsPerSample + 7) / 8)
		si.TotalSamples = samples
		si.ExpectedPCMBytes = samples * uint64(si.Channels) * bytesPerSample
		if si.MD5 != zeroMD5 {
			return si, nil
		}
		patchedPath, patchErr := copyWithPatchedSamples(input, samples)
		if patchErr != nil {
			return StreamInfo{}, &RuntimeError{Err: patchErr}
		}
		defer func() { _ = os.Remove(patchedPath) }()
		reencInput = patchedPath
	}
	tmp, err := os.CreateTemp("", "ncly-flac-ref-*.flac")
	if err != nil {
		return StreamInfo{}, &RuntimeError{Err: err}
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer func() { _ = os.Remove(tmpPath) }()
	res, err := c.execProgram(ctx, call, input, []string{
		"--silent", "--force", "--no-padding", "-0",
		"-o", platform.FileArg(tmpPath),
		"--", platform.FileArg(reencInput),
	})
	if err != nil {
		return StreamInfo{}, err
	}
	if res.Exit != 0 {
		return StreamInfo{}, mapStderr(input, res.Stderr)
	}
	ref, err := VerifyEncodedFLAC(tmpPath)
	if err != nil {
		return StreamInfo{}, &RuntimeError{Err: fmt.Errorf("failed to resolve streamed FLAC metadata: %w", err)}
	}
	return ref, nil
}

// Test verifies the integrity and embedded MD5 of one local FLAC file.
func (c Client) Test(ctx context.Context, call provider.Call, input string) (TestResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return TestResult{}, err
	}
	if err := checkInput(input); err != nil {
		return TestResult{}, err
	}
	res, err := c.execProgram(ctx, call, input, []string{"--silent", "-t", "--", platform.FileArg(input)})
	if err != nil {
		return TestResult{}, err
	}
	if res.Exit != 0 {
		return TestResult{}, mapStderr(input, res.Stderr)
	}
	return TestResult{Input: input, Valid: true}, nil
}
