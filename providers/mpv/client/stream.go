package client

import (
	"bytes"
	"context"
	"os"
)

type StreamDumpReq struct {
	Input  string
	Output string
	Common CommonOpts
}

type StreamDumpResult struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

type StreamRecordReq struct {
	Input  string
	Output string
	Range  RangeOpts
	Common CommonOpts
}

type StreamRecordResult struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

type StatsReq struct {
	Input   string
	Output  string
	NoAudio bool
	NoVideo bool
	Range   RangeOpts
	Common  CommonOpts
}

type StatsResult struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
	Events int    `json:"events"`
}

func (c *Client) StreamDump(ctx context.Context, req StreamDumpReq) (StreamDumpResult, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return StreamDumpResult{}, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return StreamDumpResult{}, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return StreamDumpResult{}, err
	}
	commonArgs, err := buildCommonArgs(req.Common)
	if err != nil {
		return StreamDumpResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StreamDumpResult{}, err
	}
	defer staged.cleanup()

	args := append(headlessBaseArgs(), "--stream-dump="+staged.path)
	args = append(args, commonArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStreamDump, smallOutput, runTimeout, args...); err != nil {
		return StreamDumpResult{}, err
	}
	size, err := staged.publish()
	if err != nil {
		return StreamDumpResult{}, err
	}
	return StreamDumpResult{Input: req.Input, Output: req.Output, Bytes: size}, nil
}

func (c *Client) StreamRecord(ctx context.Context, req StreamRecordReq) (StreamRecordResult, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return StreamRecordResult{}, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return StreamRecordResult{}, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return StreamRecordResult{}, err
	}
	commonArgs, err := buildCommonArgs(req.Common)
	if err != nil {
		return StreamRecordResult{}, err
	}
	rangeArgs, err := buildRangeArgs(req.Range)
	if err != nil {
		return StreamRecordResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StreamRecordResult{}, err
	}
	defer staged.cleanup()

	args := append(headlessBaseArgs(), "--vo=null", "--ao=null", "--stream-record="+staged.path)
	args = append(args, commonArgs...)
	args = append(args, rangeArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStreamRecord, smallOutput, runTimeout, args...); err != nil {
		return StreamRecordResult{}, err
	}
	size, err := staged.publish()
	if err != nil {
		return StreamRecordResult{}, err
	}
	return StreamRecordResult{Input: req.Input, Output: req.Output, Bytes: size}, nil
}

func (c *Client) DumpStats(ctx context.Context, req StatsReq) (StatsResult, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return StatsResult{}, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return StatsResult{}, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return StatsResult{}, err
	}
	if req.NoAudio && req.NoVideo {
		return StatsResult{}, &UsageError{Name: "no-video", HintKey: "no_streams", Reason: "cannot disable both audio and video"}
	}
	commonArgs, err := buildCommonArgs(req.Common)
	if err != nil {
		return StatsResult{}, err
	}
	rangeArgs, err := buildRangeArgs(req.Range)
	if err != nil {
		return StatsResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StatsResult{}, err
	}
	defer staged.cleanup()

	args := append(headlessBaseArgs(), "--vo=null", "--ao=null", "--dump-stats="+staged.path)
	if req.NoAudio {
		args = append(args, "--no-audio")
	}
	if req.NoVideo {
		args = append(args, "--no-video")
	}
	args = append(args, commonArgs...)
	args = append(args, rangeArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStats, smallOutput, runTimeout, args...); err != nil {
		return StatsResult{}, err
	}
	data, err := os.ReadFile(staged.path)
	if err != nil || len(data) == 0 {
		return StatsResult{}, &OutputFailedError{Reason: "mpv produced no stats file"}
	}
	events := bytes.Count(data, []byte("\n"))
	size, err := staged.publish()
	if err != nil {
		return StatsResult{}, err
	}
	return StatsResult{Input: req.Input, Output: req.Output, Bytes: size, Events: events}, nil
}
