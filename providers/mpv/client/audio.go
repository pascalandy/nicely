package client

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

type AudioExtractReq struct {
	Input   string
	Output  string
	Force   bool
	Raw     bool
	Append  bool
	Tracks  TrackOpts
	Range   RangeOpts
	Filters FilterOpts
	Common  CommonOpts
}

type AudioExtractResult struct {
	Output       string `json:"output"`
	Bytes        int64  `json:"bytes"`
	Format       string `json:"format"`
	SampleRate   int    `json:"sample_rate"`
	Channels     int    `json:"channels"`
	SampleFormat string `json:"sample_format"`
}

func ValidateAudioExtractReq(req AudioExtractReq) ([]string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return nil, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return nil, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return nil, err
	}
	if req.Append && !req.Raw {
		return nil, &UsageError{Name: "append", HintKey: "pcm_append", Reason: "append requires raw pcm output without wave headers"}
	}
	var args []string
	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return BuildCommonArgs(req.Common) },
		func() ([]string, error) { return BuildTrackArgs(req.Tracks) },
		func() ([]string, error) { return BuildRangeArgs(req.Range) },
		func() ([]string, error) { return BuildFilterArgs(req.Filters) },
	} {
		extra, err := build()
		if err != nil {
			return nil, err
		}
		args = append(args, extra...)
	}
	return args, nil
}

func (c *Client) ExtractAudio(ctx context.Context, req AudioExtractReq) (AudioExtractResult, error) {
	optArgs, err := ValidateAudioExtractReq(req)
	if err != nil {
		return AudioExtractResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return AudioExtractResult{}, err
	}
	defer staged.cleanup()

	// Copy any existing file into the staged path so append never mutates the destination on failure.
	if req.Append {
		if err := copyIfExists(staged.dest, staged.path); err != nil {
			return AudioExtractResult{}, &OutputFailedError{Reason: "could not stage existing audio for append"}
		}
	}

	waveHeader := "yes"
	format := "wav"
	if req.Raw {
		waveHeader = "no"
		format = "pcm"
	}
	args := append(HeadlessBaseArgs(),
		"--no-video",
		"--vo=null",
		"--ao=pcm",
		"--ao-pcm-file="+staged.path,
		"--ao-pcm-waveheader="+waveHeader,
	)
	if req.Append {
		args = append(args, "--ao-pcm-append=yes")
	}
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	raw, err := c.invoke(ctx, req.Input, modeAudioExtract, smallOutput, runTimeout, args...)
	if err != nil {
		return AudioExtractResult{}, err
	}
	rate, ch, sampleFmt, err := parsePCMInfo(raw.stdout)
	if err != nil {
		return AudioExtractResult{}, err
	}
	size, err := staged.publish(req.Force)
	if err != nil {
		return AudioExtractResult{}, err
	}
	return AudioExtractResult{
		Output:       req.Output,
		Bytes:        size,
		Format:       format,
		SampleRate:   rate,
		Channels:     ch,
		SampleFormat: sampleFmt,
	}, nil
}

// ExtractAudioWAV extracts audio with a WAVE container header.
func (c *Client) ExtractAudioWAV(ctx context.Context, req AudioExtractReq) (AudioExtractResult, error) {
	req.Raw = false
	req.Append = false
	return c.ExtractAudio(ctx, req)
}

// ExtractAudioPCM extracts raw PCM audio, optionally appending atomically.
func (c *Client) ExtractAudioPCM(ctx context.Context, req AudioExtractReq) (AudioExtractResult, error) {
	req.Raw = true
	return c.ExtractAudio(ctx, req)
}

func copyIfExists(src, dst string) error {
	in, err := os.Open(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func parsePCMInfo(stdout []byte) (int, int, string, error) {
	for line := range strings.SplitSeq(string(stdout), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "[ao/pcm] PCM: Samplerate: ")
		if !ok {
			continue
		}
		ratePart, afterRate, found := strings.Cut(rest, " Hz Channels: ")
		if !found {
			return 0, 0, "", &RuntimeError{Reason: "mpv returned malformed pcm audio summary"}
		}
		chPart, fmtPart, found := strings.Cut(afterRate, " Format: ")
		if !found {
			return 0, 0, "", &RuntimeError{Reason: "mpv returned malformed pcm audio summary"}
		}
		rate, rErr := strconv.Atoi(strings.TrimSpace(ratePart))
		ch, cErr := strconv.Atoi(strings.TrimSpace(chPart))
		sampleFmt := strings.TrimSpace(fmtPart)
		if rErr != nil || cErr != nil || rate <= 0 || ch <= 0 || sampleFmt == "" {
			return 0, 0, "", &RuntimeError{Reason: "mpv returned malformed pcm audio summary"}
		}
		return rate, ch, sampleFmt, nil
	}
	return 0, 0, "", &RuntimeError{Reason: "mpv returned no pcm audio summary"}
}
