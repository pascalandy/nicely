package client

import (
	"context"
	"strconv"
)

// ConvertReq configures general single-file transcoding.
type ConvertReq struct {
	Input              string
	ExtraInput         string
	Output             string
	Format             string
	InputFormat        string
	VideoCodec         string
	AudioCodec         string
	SubtitleCodec      string
	VideoBitrate       string
	AudioBitrate       string
	MinRate            string
	MaxRate            string
	BufSize            string
	GOPSize            *int
	BFrames            *int
	LMax               string
	Quality            string
	Profile            string
	PixelFormat        string
	BitsPerRawSample   *int
	Target             string
	LimitSize          *int64
	Bitexact           bool
	VideoFilter        string
	AudioFilter        string
	Duration           string
	Start              string
	ForceKeyFrames     string
	RCOverride         string
	IntraMatrix        string
	InterMatrix        string
	ChromaIntraMatrix  string
	ReinitOpts         string
	VStatsFile         string
	VStatsVersion      *int
	StatsEncPre        string
	StatsEncPreFmt     string
	StatsEncPost       string
	StatsEncPostFmt    string
	StatsMuxPre        string
	StatsMuxPreFmt     string
	PresetFile         string
	PresetDir          string
	PresetName         string
	VideoPresetName    string
	AudioPresetName    string
	SubtitlePresetName string
	Common             CommonOpts
}

// Convert transcodes or packages input into a staged output file.
func (c *Client) Convert(ctx context.Context, req ConvertReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	inputs := []string{req.Input}
	if req.ExtraInput != "" {
		if err := ValidateInputFile(req.ExtraInput, "extra-input"); err != nil {
			return WriteResult{}, err
		}
		inputs = append(inputs, req.ExtraInput)
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}

	var extraGlobal, inArgs, outArgs []string
	extraEnv := map[string]string{}
	if req.PresetDir != "" {
		extraEnv["FFMPEG_DATADIR"] = req.PresetDir
		extraEnv["AVCONV_DATADIR"] = req.PresetDir
	}
	if req.VStatsFile != "" {
		extraGlobal = append(extraGlobal, "-vstats_file", fileArg(req.VStatsFile))
	}
	if req.VStatsVersion != nil {
		extraGlobal = append(extraGlobal, "-vstats_version", strconv.Itoa(*req.VStatsVersion))
	}
	if req.InputFormat != "" {
		inArgs = append(inArgs, "-f", req.InputFormat)
	}
	if req.Start != "" {
		inArgs = append(inArgs, "-ss", req.Start)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))
	if req.ExtraInput != "" {
		inArgs = append(inArgs, "-i", fileArg(req.ExtraInput))
	}

	outArgs = appendConvertOutput(outArgs, req)
	return c.runWrite(ctx, writeInvocation{
		inputs: inputs, output: req.Output, common: req.Common,
		extraGlobal: extraGlobal, extraEnv: extraEnv,
		inputArgs: inArgs, outputArgs: outArgs, format: req.Format,
	})
}

func validateConvertReq(req ConvertReq) error {
	if err := ValidateTarget(req.Target); err != nil {
		return err
	}
	if req.BitsPerRawSample != nil && *req.BitsPerRawSample <= 0 {
		return positiveError("bits-per-raw-sample")
	}
	if req.GOPSize != nil && *req.GOPSize <= 0 {
		return positiveError("gop-size")
	}
	if req.BFrames != nil && *req.BFrames < 0 {
		return nonNegativeError("b-frames")
	}
	if req.LimitSize != nil && *req.LimitSize <= 0 {
		return positiveError("limit-size")
	}
	if req.VStatsVersion != nil && (*req.VStatsVersion != 1 && *req.VStatsVersion != 2) {
		return &UsageError{Name: "vstats-version", HintKey: "vstats_version", Reason: "vstats-version must be 1 or 2"}
	}
	if req.PresetFile != "" {
		if err := ValidateInputFile(req.PresetFile, "preset-file"); err != nil {
			return err
		}
	}
	extras := [][2]string{
		{req.VStatsFile, "vstats-file"},
		{req.StatsEncPre, "stats-enc-pre"},
		{req.StatsEncPost, "stats-enc-post"},
		{req.StatsMuxPre, "stats-mux-pre"},
	}
	for i, pair := range extras {
		if pair[0] == "" {
			continue
		}
		if err := ValidateOutputFile(pair[0], pair[1]); err != nil {
			return err
		}
		for _, other := range []string{req.Input, req.ExtraInput, req.Output, req.Common.ReportFile} {
			if err := ValidateDistinctPaths(other, pair[0], pair[1]); err != nil {
				return err
			}
		}
		for j := i + 1; j < len(extras); j++ {
			if err := ValidateDistinctPaths(pair[0], extras[j][0], extras[j][1]); err != nil {
				return err
			}
		}
	}
	return nil
}

func appendConvertOutput(args []string, req ConvertReq) []string {
	if req.Duration != "" {
		args = append(args, "-t", req.Duration)
	}
	if req.Target != "" {
		args = append(args, "-target", req.Target)
	}
	if req.VideoCodec != "" {
		args = append(args, "-c:v", req.VideoCodec)
	}
	if req.VideoPresetName != "" {
		args = append(args, "-vpre", req.VideoPresetName)
	}
	if req.PresetName != "" {
		args = append(args, "-pre:v", req.PresetName)
	}
	if req.AudioCodec != "" {
		args = append(args, "-c:a", req.AudioCodec)
	}
	if req.AudioPresetName != "" {
		args = append(args, "-apre", req.AudioPresetName)
	}
	if req.SubtitleCodec != "" {
		args = append(args, "-c:s", req.SubtitleCodec)
	}
	if req.SubtitlePresetName != "" {
		args = append(args, "-spre", req.SubtitlePresetName)
	}
	if req.PresetFile != "" {
		args = append(args, "-fpre", fileArg(req.PresetFile))
	}
	if req.VideoBitrate != "" {
		args = append(args, "-b:v", req.VideoBitrate)
	}
	if req.AudioBitrate != "" {
		args = append(args, "-b:a", req.AudioBitrate)
	}
	if req.MinRate != "" {
		args = append(args, "-minrate", req.MinRate)
	}
	if req.MaxRate != "" {
		args = append(args, "-maxrate", req.MaxRate)
	}
	if req.BufSize != "" {
		args = append(args, "-bufsize", req.BufSize)
	}
	if req.GOPSize != nil {
		args = append(args, "-g", strconv.Itoa(*req.GOPSize))
	}
	if req.BFrames != nil {
		args = append(args, "-bf", strconv.Itoa(*req.BFrames))
	}
	if req.LMax != "" {
		args = append(args, "-lmax", req.LMax)
	}
	if req.Quality != "" {
		args = append(args, "-q:v", req.Quality)
	}
	if req.Profile != "" {
		args = append(args, "-profile:v", req.Profile)
	}
	if req.PixelFormat != "" {
		args = append(args, "-pix_fmt", req.PixelFormat)
	}
	if req.BitsPerRawSample != nil {
		args = append(args, "-bits_per_raw_sample", strconv.Itoa(*req.BitsPerRawSample))
	}
	if req.LimitSize != nil {
		args = append(args, "-fs", strconv.FormatInt(*req.LimitSize, 10))
	}
	if req.Bitexact {
		args = append(args, "-bitexact")
	}
	if req.VideoFilter != "" {
		args = append(args, "-filter:v", req.VideoFilter)
	}
	if req.AudioFilter != "" {
		args = append(args, "-filter:a", req.AudioFilter)
	}
	if req.ForceKeyFrames != "" {
		args = append(args, "-force_key_frames", req.ForceKeyFrames)
	}
	if req.RCOverride != "" {
		args = append(args, "-rc_override", req.RCOverride)
	}
	if req.IntraMatrix != "" {
		args = append(args, "-intra_matrix", req.IntraMatrix)
	}
	if req.InterMatrix != "" {
		args = append(args, "-inter_matrix", req.InterMatrix)
	}
	if req.ChromaIntraMatrix != "" {
		args = append(args, "-chroma_intra_matrix", req.ChromaIntraMatrix)
	}
	if req.ReinitOpts != "" {
		args = append(args, "-reinit_opts:v", req.ReinitOpts)
	}
	if req.StatsEncPre != "" {
		args = append(args, "-stats_enc_pre", fileArg(req.StatsEncPre))
	}
	if req.StatsEncPreFmt != "" {
		args = append(args, "-stats_enc_pre_fmt", req.StatsEncPreFmt)
	}
	if req.StatsEncPost != "" {
		args = append(args, "-stats_enc_post", fileArg(req.StatsEncPost))
	}
	if req.StatsEncPostFmt != "" {
		args = append(args, "-stats_enc_post_fmt", req.StatsEncPostFmt)
	}
	if req.StatsMuxPre != "" {
		args = append(args, "-stats_mux_pre", fileArg(req.StatsMuxPre))
	}
	if req.StatsMuxPreFmt != "" {
		args = append(args, "-stats_mux_pre_fmt", req.StatsMuxPreFmt)
	}
	return args
}
