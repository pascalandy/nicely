package client

import (
	"bytes"
	"context"
	"os"
)

type StreamDumpReq struct {
	Input  string
	Output string
	Force  bool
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
	Force  bool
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
	Force   bool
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

func ValidateStreamDumpReq(req StreamDumpReq) ([]string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return nil, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return nil, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return nil, err
	}
	return BuildCommonArgs(req.Common)
}

func ValidateStreamRecordReq(req StreamRecordReq) ([]string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return nil, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return nil, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return nil, err
	}
	commonArgs, err := BuildCommonArgs(req.Common)
	if err != nil {
		return nil, err
	}
	rangeArgs, err := BuildRangeArgs(req.Range)
	if err != nil {
		return nil, err
	}
	return append(commonArgs, rangeArgs...), nil
}

func ValidateStatsReq(req StatsReq) ([]string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return nil, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return nil, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return nil, err
	}
	if req.NoAudio && req.NoVideo {
		return nil, &UsageError{Name: "no-video", HintKey: "no_streams", Reason: "cannot disable both audio and video"}
	}
	var args []string
	if req.NoAudio {
		args = append(args, "--no-audio")
	}
	if req.NoVideo {
		args = append(args, "--no-video")
	}
	commonArgs, err := BuildCommonArgs(req.Common)
	if err != nil {
		return nil, err
	}
	rangeArgs, err := BuildRangeArgs(req.Range)
	if err != nil {
		return nil, err
	}
	args = append(args, commonArgs...)
	args = append(args, rangeArgs...)
	return args, nil
}

func (c *Client) StreamDump(ctx context.Context, req StreamDumpReq) (StreamDumpResult, error) {
	optArgs, err := ValidateStreamDumpReq(req)
	if err != nil {
		return StreamDumpResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StreamDumpResult{}, err
	}
	defer staged.cleanup()

	args := append(HeadlessBaseArgs(), "--stream-dump="+staged.path)
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStreamDump, smallOutput, runTimeout, args...); err != nil {
		return StreamDumpResult{}, err
	}
	size, err := staged.publish(ctx, req.Force)
	if err != nil {
		return StreamDumpResult{}, err
	}
	return StreamDumpResult{Input: req.Input, Output: req.Output, Bytes: size}, nil
}

func (c *Client) StreamRecord(ctx context.Context, req StreamRecordReq) (StreamRecordResult, error) {
	optArgs, err := ValidateStreamRecordReq(req)
	if err != nil {
		return StreamRecordResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StreamRecordResult{}, err
	}
	defer staged.cleanup()

	args := append(HeadlessBaseArgs(), "--vo=null", "--ao=null", "--stream-record="+staged.path)
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStreamRecord, smallOutput, runTimeout, args...); err != nil {
		return StreamRecordResult{}, err
	}
	size, err := staged.publish(ctx, req.Force)
	if err != nil {
		return StreamRecordResult{}, err
	}
	return StreamRecordResult{Input: req.Input, Output: req.Output, Bytes: size}, nil
}

func (c *Client) DumpStats(ctx context.Context, req StatsReq) (StatsResult, error) {
	optArgs, err := ValidateStatsReq(req)
	if err != nil {
		return StatsResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return StatsResult{}, err
	}
	defer staged.cleanup()

	args := append(HeadlessBaseArgs(), "--vo=null", "--ao=null", "--dump-stats="+staged.path)
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeStats, smallOutput, runTimeout, args...); err != nil {
		return StatsResult{}, err
	}
	data, err := os.ReadFile(staged.path)
	if err != nil || len(data) == 0 {
		return StatsResult{}, &OutputFailedError{Reason: "mpv produced no stats file"}
	}
	events := bytes.Count(data, []byte("\n"))
	size, err := staged.publish(ctx, req.Force)
	if err != nil {
		return StatsResult{}, err
	}
	return StatsResult{Input: req.Input, Output: req.Output, Bytes: size, Events: events}, nil
}
