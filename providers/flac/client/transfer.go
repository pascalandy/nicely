package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// EncodeRequest describes one flac encode call or dry run.
type EncodeRequest struct {
	Input  string
	Output string
	Level  int
	Force  bool
	DryRun bool
}

// EncodeResult reports a completed or planned encode.
type EncodeResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Level        int
	Overwrite    bool
	DryRun       bool
}

// DecodeRequest describes one flac decode call or dry run.
type DecodeRequest struct {
	Input  string
	Output string
	Force  bool
	DryRun bool
}

// DecodeResult reports a completed or planned decode.
type DecodeResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

// AnalyzeRequest describes one flac analyze call or dry run.
type AnalyzeRequest struct {
	Input  string
	Output string
	Force  bool
	DryRun bool
}

// AnalyzeResult reports a completed or planned analysis report write.
type AnalyzeResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

func isClientError(err error) bool {
	var wrapErr *WrapOutcomeError
	var notFound *FileNotFoundError
	var perm *PermissionDeniedError
	var invalid *InvalidAudioError
	var usage *UsageError
	var runtimeErr *RuntimeError
	return errors.As(err, &wrapErr) || errors.As(err, &notFound) || errors.As(err, &perm) ||
		errors.As(err, &invalid) || errors.As(err, &usage) || errors.As(err, &runtimeErr)
}

func verifyPrefix(r io.Reader, want []byte, label string) error {
	head := make([]byte, len(want))
	if _, err := io.ReadFull(r, head); err != nil {
		return &RuntimeError{Err: fmt.Errorf("short %s output: %w", label, err)}
	}
	if !bytes.Equal(head, want) {
		return &RuntimeError{Err: fmt.Errorf("unexpected %s header", label)}
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return &RuntimeError{Err: err}
	}
	return nil
}

func verifyEncodedMatchesInput(inputPath string, staged StreamInfo) error {
	if wav, err := ParseWAVInfo(inputPath); err == nil {
		if staged.Channels != wav.Channels || staged.SampleRate != wav.SampleRate ||
			staged.TotalSamples != wav.TotalSamples || staged.MD5 != wav.SignedPCMMD5 {
			return &RuntimeError{Err: fmt.Errorf("encoded FLAC metadata does not match input WAV")}
		}
		return nil
	}
	if inSI, err := ParseStreamInfo(inputPath); err == nil {
		if staged.Channels != inSI.Channels || staged.SampleRate != inSI.SampleRate || staged.BitsPerSample != inSI.BitsPerSample {
			return &RuntimeError{Err: fmt.Errorf("re-encoded FLAC format does not match input FLAC")}
		}
		if inSI.TotalSamples > 0 && staged.TotalSamples != inSI.TotalSamples {
			return &RuntimeError{Err: fmt.Errorf("re-encoded FLAC sample count does not match input FLAC")}
		}
		if inSI.MD5 != zeroMD5 && staged.MD5 != inSI.MD5 {
			return &RuntimeError{Err: fmt.Errorf("re-encoded FLAC MD5 does not match input FLAC")}
		}
	}
	return nil
}

// Encode validates inputs, encodes via FileOutput with --verify, and verifies FLAC structure, input PCM MD5, and flac -t.
func (c Client) Encode(ctx context.Context, call provider.Call, req EncodeRequest) (EncodeResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return EncodeResult{}, err
	}
	if req.Level < 0 || req.Level > 8 {
		return EncodeResult{}, &UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "level out of range"}
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return EncodeResult{}, err
	}
	result := EncodeResult{
		Input: req.Input, Output: req.Output, Level: req.Level, Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	written, err := out.Publish(
		func(stagePath string) error {
			args := []string{
				"--silent", "--force", "--verify",
				fmt.Sprintf("-%d", req.Level),
				"-o", platform.FileArg(stagePath),
				"--", platform.FileArg(req.Input),
			}
			res, execErr := c.execProgram(ctx, call, req.Input, args)
			if execErr != nil {
				return execErr
			}
			if res.Exit != 0 {
				return mapStderr(req.Input, res.Stderr)
			}
			stagedSI, verifyErr := VerifyEncodedFLAC(stagePath)
			if verifyErr != nil {
				return &RuntimeError{Err: verifyErr}
			}
			if matchErr := verifyEncodedMatchesInput(req.Input, stagedSI); matchErr != nil {
				return matchErr
			}
			checkRes, checkErr := c.execProgram(ctx, call, stagePath, []string{"--silent", "-t", "--", platform.FileArg(stagePath)})
			if checkErr != nil {
				return checkErr
			}
			if checkRes.Exit != 0 {
				return &RuntimeError{Err: fmt.Errorf("staged FLAC failed integrity verification")}
			}
			return nil
		},
		func(r io.Reader) error { return verifyPrefix(r, flacMagic, "FLAC") },
	)
	if err != nil {
		if isClientError(err) {
			return EncodeResult{}, err
		}
		return EncodeResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// Decode validates inputs, decodes FLAC to WAV via FileOutput, and verifies WAV framing, PCM length, and MD5 before publication.
func (c Client) Decode(ctx context.Context, call provider.Call, req DecodeRequest) (DecodeResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return DecodeResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return DecodeResult{}, err
	}
	result := DecodeResult{Input: req.Input, Output: req.Output, Overwrite: overwrite, DryRun: req.DryRun}
	if req.DryRun {
		return result, nil
	}
	written, err := out.Publish(
		func(stagePath string) error {
			args := []string{
				"--silent", "--force", "-d",
				"-o", platform.FileArg(stagePath),
				"--", platform.FileArg(req.Input),
			}
			res, execErr := c.execProgram(ctx, call, req.Input, args)
			if execErr != nil {
				return execErr
			}
			if res.Exit != 0 {
				return mapStderr(req.Input, res.Stderr)
			}
			si, siErr := c.resolveStreamInfo(ctx, call, req.Input)
			if siErr != nil {
				return siErr
			}
			if verifyErr := VerifyDecodedWAV(stagePath, si); verifyErr != nil {
				return &RuntimeError{Err: verifyErr}
			}
			return nil
		},
		func(r io.Reader) error { return verifyPrefix(r, riffMagic, "WAV") },
	)
	if err != nil {
		if isClientError(err) {
			return DecodeResult{}, err
		}
		return DecodeResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// Analyze writes a frame-level text analysis report via FileOutput and validates frame headers, subframes, and sample totals.
func (c Client) Analyze(ctx context.Context, call provider.Call, req AnalyzeRequest) (AnalyzeResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return AnalyzeResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return AnalyzeResult{}, err
	}
	result := AnalyzeResult{Input: req.Input, Output: req.Output, Overwrite: overwrite, DryRun: req.DryRun}
	if req.DryRun {
		return result, nil
	}
	written, err := out.Publish(
		func(stagePath string) error {
			args := []string{
				"--silent", "--force", "-a",
				"-o", platform.FileArg(stagePath),
				"--", platform.FileArg(req.Input),
			}
			res, execErr := c.execProgram(ctx, call, req.Input, args)
			if execErr != nil {
				return execErr
			}
			if res.Exit != 0 {
				return mapStderr(req.Input, res.Stderr)
			}
			si, siErr := ParseStreamInfo(req.Input)
			if siErr != nil {
				return &RuntimeError{Err: siErr}
			}
			if _, verifyErr := VerifyAnalysisReport(stagePath, si); verifyErr != nil {
				return &RuntimeError{Err: verifyErr}
			}
			return nil
		},
		func(r io.Reader) error { return verifyPrefix(r, []byte("frame="), "analysis") },
	)
	if err != nil {
		if isClientError(err) {
			return AnalyzeResult{}, err
		}
		return AnalyzeResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}
