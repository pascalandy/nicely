package client

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
)

// StreamInfo holds typed metadata for one input media stream.
type StreamInfo struct {
	Index    string            `json:"index"`
	Type     string            `json:"type"`
	Codec    string            `json:"codec"`
	Details  string            `json:"details"`
	Language string            `json:"language,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ChapterInfo holds one chapter parsed from ffmetadata.
type ChapterInfo struct {
	TimeBase string            `json:"time_base"`
	Start    int64             `json:"start"`
	End      int64             `json:"end"`
	Tags     map[string]string `json:"tags,omitempty"`
}

// InspectResult holds typed container, stream, metadata, and optional debug details.
type InspectResult struct {
	Input       string            `json:"input"`
	Format      string            `json:"format"`
	Duration    string            `json:"duration"`
	Start       string            `json:"start,omitempty"`
	Bitrate     string            `json:"bitrate,omitempty"`
	Streams     []StreamInfo      `json:"streams"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Chapters    []ChapterInfo     `json:"chapters,omitempty"`
	Graph       map[string]any    `json:"graph,omitempty"`
	GraphFile   string            `json:"graph_file,omitempty"`
	PacketLines int               `json:"packet_lines,omitempty"`
	DebugLines  int               `json:"debug_lines,omitempty"`
}

// InspectReq configures ffmpeg inspection of a media file.
type InspectReq struct {
	Input           string
	InputFormat     string
	IncludeGraph    bool
	GraphFile       string
	GraphFormat     string
	DumpPackets     bool
	DumpHex         bool
	DebugTimestamps bool
	Duration        string
	Common          CommonOpts
}

// MetadataResult holds parsed ffmetadata tags and chapters.
type MetadataResult struct {
	Input    string            `json:"input"`
	Tags     map[string]string `json:"tags"`
	Chapters []ChapterInfo     `json:"chapters"`
}

// MetadataReadReq configures ffmetadata extraction.
type MetadataReadReq struct {
	Input       string
	MapMetadata string
	Common      CommonOpts
}

// VerifyReq configures full stream decode verification via -f null -.
type VerifyReq struct {
	Input        string
	StrictError  bool
	MaxErrorRate *float64
	AbortOn      string
	Common       CommonOpts
}

// VerifyResult reports the outcome of ffmpeg stream decode verification.
type VerifyResult struct {
	Input      string         `json:"input"`
	Valid      bool           `json:"valid"`
	Progress   *ProgressInfo  `json:"progress,omitempty"`
	Benchmark  *BenchmarkInfo `json:"benchmark,omitempty"`
	ReportFile string         `json:"report_file,omitempty"`
}

// Inspect reads container info, streams, metadata, and optional graph or packet dumps.
func (c *Client) Inspect(ctx context.Context, req InspectReq) (InspectResult, error) {
	if req.Input == "" {
		return InspectResult{}, missing("input")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return InspectResult{}, err
	}
	if err := req.Validate(); err != nil {
		return InspectResult{}, err
	}
	b, reportStaged, err := prepareCommonArgs(req.Common)
	if err != nil {
		return InspectResult{}, err
	}
	defer reportStaged.cleanup()
	if req.GraphFile != "" {
		if err := ValidateOutputFile(req.GraphFile, "graph-file"); err != nil {
			return InspectResult{}, err
		}
		if err := ValidateDistinctPaths(req.Input, req.GraphFile, "graph-file"); err != nil {
			return InspectResult{}, err
		}
	}

	args := append([]string{}, b.global...)
	var tempGraph string
	if req.IncludeGraph || req.GraphFile != "" {
		format := req.GraphFormat
		if format == "" {
			format = "json"
		}
		args = append(args, "-print_graphs", "-print_graphs_format", format)
		if req.GraphFile != "" {
			args = append(args, "-print_graphs_file", fileArg(req.GraphFile))
		} else {
			f, createErr := os.CreateTemp("", "ncly-ffmpeg-graph-*.json")
			if createErr != nil {
				return InspectResult{}, &RuntimeError{Reason: "could not create temp graph file"}
			}
			tempGraph = f.Name()
			_ = f.Close()
			defer func() { _ = os.Remove(tempGraph) }()
			args = append(args, "-print_graphs_file", tempGraph)
		}
	}
	if req.DumpPackets {
		args = append(args, "-dump")
	}
	if req.DumpHex {
		args = append(args, "-hex")
	}
	if req.DebugTimestamps {
		args = append(args, "-debug_ts")
	}
	args = append(args, b.input...)
	if req.InputFormat != "" {
		args = append(args, "-f", req.InputFormat)
	}
	args = append(args, "-i", fileArg(req.Input))
	args = append(args, b.output...)
	if req.Duration != "" {
		args = append(args, "-t", req.Duration)
	}
	outFmt := "ffmetadata"
	if req.IncludeGraph || req.GraphFile != "" || req.DumpPackets || req.DumpHex || req.DebugTimestamps {
		outFmt = "null"
	}
	args = append(args, "-f", outFmt, "-")

	capture := smallOutput
	if outFmt == "null" {
		capture = discardOutput
	}
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: capture, input: req.Input, extraEnv: b.env, args: args,
	})
	if err != nil {
		return InspectResult{}, err
	}
	res, err := parseInspectStderr(req.Input, string(raw.stderr))
	if err != nil {
		return InspectResult{}, err
	}
	if outFmt == "ffmetadata" {
		tags, chapters, parseErr := parseFFMetadata(string(raw.stdout))
		if parseErr != nil {
			return InspectResult{}, parseErr
		}
		if len(tags) > 0 {
			res.Metadata = tags
		}
		res.Chapters = chapters
	}
	if tempGraph != "" {
		graphData, readErr := os.ReadFile(tempGraph)
		if readErr != nil {
			return InspectResult{}, malformed("execution graph")
		}
		var graph map[string]any
		if jsonErr := json.Unmarshal(graphData, &graph); jsonErr != nil || graph["graphs"] == nil {
			return InspectResult{}, malformed("execution graph JSON")
		}
		res.Graph = graph
	}
	if req.GraphFile != "" {
		res.GraphFile = req.GraphFile
	}
	if req.DumpPackets || req.DumpHex {
		res.PacketLines = countPrefixLines(string(raw.stderr), "stream #")
	}
	if req.DebugTimestamps {
		res.DebugLines = countSubstrLines(string(raw.stderr), "pkt_pts:")
	}
	if err := reportStaged.publish(ctx); err != nil {
		return InspectResult{}, err
	}
	return res, nil
}

// ReadMetadata extracts global metadata and chapters using -f ffmetadata.
func (c *Client) ReadMetadata(ctx context.Context, req MetadataReadReq) (MetadataResult, error) {
	if req.Input == "" {
		return MetadataResult{}, missing("input")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return MetadataResult{}, err
	}
	b, reportStaged, err := prepareCommonArgs(req.Common)
	if err != nil {
		return MetadataResult{}, err
	}
	defer reportStaged.cleanup()
	args := append([]string{}, b.global...)
	args = append(args, b.input...)
	args = append(args, "-i", fileArg(req.Input))
	args = append(args, b.output...)
	mapMeta := req.MapMetadata
	if mapMeta == "" {
		mapMeta = "0"
	}
	args = append(args, "-map_metadata", mapMeta, "-f", "ffmetadata", "-")
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: smallOutput, input: req.Input, extraEnv: b.env, args: args,
	})
	if err != nil {
		return MetadataResult{}, err
	}
	tags, chapters, err := parseFFMetadata(string(raw.stdout))
	if err != nil {
		return MetadataResult{}, err
	}
	if err := reportStaged.publish(ctx); err != nil {
		return MetadataResult{}, err
	}
	return MetadataResult{Input: req.Input, Tags: tags, Chapters: chapters}, nil
}

// Verify decodes all media streams to the null muxer and fails on decode errors.
func (c *Client) Verify(ctx context.Context, req VerifyReq) (VerifyResult, error) {
	if req.Input == "" {
		return VerifyResult{}, missing("input")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return VerifyResult{}, err
	}
	if err := req.Validate(); err != nil {
		return VerifyResult{}, err
	}
	b, reportStaged, err := prepareCommonArgs(req.Common)
	if err != nil {
		return VerifyResult{}, err
	}
	defer reportStaged.cleanup()
	args := append([]string{}, b.global...)
	if req.StrictError {
		args = append(args, "-xerror")
	}
	if req.MaxErrorRate != nil {
		args = append(args, "-max_error_rate", strconv.FormatFloat(*req.MaxErrorRate, 'f', -1, 64))
	}
	if req.AbortOn != "" {
		args = append(args, "-abort_on", req.AbortOn)
	}
	args = append(args, b.input...)
	args = append(args, "-i", fileArg(req.Input))
	args = append(args, b.output...)
	args = append(args, "-map", "0:v?", "-map", "0:a?", "-map", "0:s?", "-c:s", "copy", "-f", "null", "-")

	capture := discardOutput
	if req.Common.Progress {
		capture = smallOutput
	}
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeVerify, output: capture, unbounded: true, input: req.Input, extraEnv: b.env, args: args,
	})
	if err != nil {
		return VerifyResult{}, err
	}
	if err := reportStaged.publish(ctx); err != nil {
		return VerifyResult{}, err
	}
	res := VerifyResult{Input: req.Input, Valid: true, ReportFile: req.Common.ReportFile}
	if req.Common.Progress {
		progress, parseErr := parseProgress(string(raw.stdout))
		if parseErr != nil {
			return VerifyResult{}, parseErr
		}
		res.Progress = progress
	}
	if req.Common.Benchmark || req.Common.BenchmarkAll {
		bench, parseErr := parseBenchmark(string(raw.stderr))
		if parseErr != nil {
			return VerifyResult{}, parseErr
		}
		res.Benchmark = bench
	}
	return res, nil
}
