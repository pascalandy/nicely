package client

import (
	"strconv"
	"strings"
)

var reportLogLevels = map[string]string{
	"quiet":   "-8",
	"panic":   "0",
	"fatal":   "8",
	"error":   "16",
	"warning": "24",
	"info":    "32",
	"verbose": "40",
	"debug":   "48",
	"trace":   "56",
}

func buildCommonArgs(opts CommonOpts) (builtCommon, error) {
	b := builtCommon{env: map[string]string{"LC_ALL": "C"}}
	if err := validateCommonRanges(opts); err != nil {
		return b, err
	}
	b.global = append(b.global, "-nostdin", "-hide_banner")
	if opts.LogLevel != "" || opts.LogRepeat || opts.LogLevelPrefix {
		spec := opts.LogLevel
		if spec == "" {
			spec = "info"
		}
		if opts.LogLevelPrefix {
			spec = "level+" + spec
		}
		if opts.LogRepeat {
			spec = "repeat+" + spec
		}
		b.global = append(b.global, "-loglevel", spec)
	}
	if opts.Stats {
		b.global = append(b.global, "-stats")
	}
	if opts.StatsPeriod != "" {
		b.global = append(b.global, "-stats_period", opts.StatsPeriod)
	}
	if opts.Progress {
		b.global = append(b.global, "-progress", "pipe:1")
	}
	if opts.ReportFile != "" {
		if err := ValidateOutputFile(opts.ReportFile, "report-file"); err != nil {
			return b, err
		}
		b.global = append(b.global, "-report")
		b.env["FFREPORT"] = "file=" + escapeFFReport(opts.ReportFile) + ":level=" + reportLogLevel(opts.LogLevel)
	}
	if opts.Benchmark {
		b.global = append(b.global, "-benchmark")
	}
	if opts.BenchmarkAll {
		b.global = append(b.global, "-benchmark_all")
	}
	appendGlobalLimits(&b, opts)
	appendInputTuning(&b, opts)
	appendOutputTuning(&b, opts)
	return b, nil
}

func appendGlobalLimits(b *builtCommon, opts CommonOpts) {
	if opts.MaxAlloc != nil {
		b.global = append(b.global, "-max_alloc", strconv.FormatInt(*opts.MaxAlloc, 10))
	}
	if opts.CPUFlags != "" {
		b.global = append(b.global, "-cpuflags", opts.CPUFlags)
	}
	if opts.CPUCount != nil {
		b.global = append(b.global, "-cpucount", strconv.Itoa(*opts.CPUCount))
	}
	if opts.TimeLimit != nil {
		b.global = append(b.global, "-timelimit", strconv.Itoa(*opts.TimeLimit))
	}
	if opts.IgnoreUnknown {
		b.global = append(b.global, "-ignore_unknown")
	}
	if opts.CopyUnknown {
		b.global = append(b.global, "-copy_unknown")
	}
	if opts.RecastMedia {
		b.global = append(b.global, "-recast_media")
	}
	if opts.FilterThreads != nil {
		b.global = append(b.global, "-filter_threads", strconv.Itoa(*opts.FilterThreads))
	}
	if opts.FilterBufferedFrames != nil {
		b.global = append(b.global, "-filter_buffered_frames", strconv.Itoa(*opts.FilterBufferedFrames))
	}
	if opts.FilterComplexThreads != nil {
		b.global = append(b.global, "-filter_complex_threads", strconv.Itoa(*opts.FilterComplexThreads))
	}
	if opts.AutoConversionFilters != nil {
		if *opts.AutoConversionFilters {
			b.global = append(b.global, "-auto_conversion_filters")
		} else {
			b.global = append(b.global, "-noauto_conversion_filters")
		}
	}
	if opts.CopyTS {
		b.global = append(b.global, "-copyts")
	}
	if opts.StartAtZero {
		b.global = append(b.global, "-start_at_zero")
	}
	if opts.CopyTB != nil {
		b.global = append(b.global, "-copytb", strconv.Itoa(*opts.CopyTB))
	}
	if opts.DTSDeltaThreshold != nil {
		b.global = append(b.global, "-dts_delta_threshold", strconv.FormatFloat(*opts.DTSDeltaThreshold, 'f', -1, 64))
	}
	if opts.DTSErrorThreshold != nil {
		b.global = append(b.global, "-dts_error_threshold", strconv.FormatFloat(*opts.DTSErrorThreshold, 'f', -1, 64))
	}
	if opts.FrameDropThreshold != nil {
		b.global = append(b.global, "-frame_drop_threshold", strconv.FormatFloat(*opts.FrameDropThreshold, 'f', -1, 64))
	}
	if opts.InitHWDevice != "" {
		b.global = append(b.global, "-init_hw_device", opts.InitHWDevice)
	}
	if opts.FilterHWDevice != "" {
		b.global = append(b.global, "-filter_hw_device", opts.FilterHWDevice)
	}
	if opts.VAAPIDevice != "" {
		b.global = append(b.global, "-vaapi_device", opts.VAAPIDevice)
	}
	if opts.QSVDevice != "" {
		b.global = append(b.global, "-qsv_device", opts.QSVDevice)
	}
}

func appendInputTuning(b *builtCommon, opts CommonOpts) {
	if opts.FindStreamInfo != nil {
		if *opts.FindStreamInfo {
			b.input = append(b.input, "-find_stream_info")
		} else {
			b.input = append(b.input, "-nofind_stream_info")
		}
	}
	if opts.ReinitFilter != nil {
		b.input = append(b.input, "-reinit_filter", strconv.Itoa(*opts.ReinitFilter))
	}
	if opts.DropChanged != nil {
		b.input = append(b.input, "-drop_changed", strconv.Itoa(*opts.DropChanged))
	}
	if opts.Discard != "" {
		b.input = append(b.input, "-discard", opts.Discard)
	}
	if opts.ReadRate != nil {
		b.input = append(b.input, "-readrate", strconv.FormatFloat(*opts.ReadRate, 'f', -1, 64))
	}
	if opts.ReadRateInitialBurst != nil {
		b.input = append(b.input, "-readrate_initial_burst", strconv.FormatFloat(*opts.ReadRateInitialBurst, 'f', -1, 64))
	}
	if opts.ReadRateCatchup != nil {
		b.input = append(b.input, "-readrate_catchup", strconv.FormatFloat(*opts.ReadRateCatchup, 'f', -1, 64))
	}
	if opts.HWAccel != "" {
		b.input = append(b.input, "-hwaccel", opts.HWAccel)
	}
	if opts.HWAccelDevice != "" {
		b.input = append(b.input, "-hwaccel_device", opts.HWAccelDevice)
	}
	if opts.HWAccelOutputFormat != "" {
		b.input = append(b.input, "-hwaccel_output_format", opts.HWAccelOutputFormat)
	}
}

func appendOutputTuning(b *builtCommon, opts CommonOpts) {
	if opts.CopyInKF {
		b.output = append(b.output, "-copyinkf")
	}
	if opts.CopyPriorSS != nil {
		b.output = append(b.output, "-copypriorss", strconv.Itoa(*opts.CopyPriorSS))
	}
	if opts.TimeBase != "" {
		b.output = append(b.output, "-time_base", opts.TimeBase)
	}
	if opts.EncTimeBase != "" {
		b.output = append(b.output, "-enc_time_base", opts.EncTimeBase)
	}
	if opts.ThreadQueueSize != nil {
		b.output = append(b.output, "-thread_queue_size", strconv.Itoa(*opts.ThreadQueueSize))
	}
	if opts.MuxDelay != nil {
		b.output = append(b.output, "-muxdelay", strconv.FormatFloat(*opts.MuxDelay, 'f', -1, 64))
	}
	if opts.MuxPreload != nil {
		b.output = append(b.output, "-muxpreload", strconv.FormatFloat(*opts.MuxPreload, 'f', -1, 64))
	}
	if opts.MaxMuxingQueueSize != nil {
		b.output = append(b.output, "-max_muxing_queue_size", strconv.Itoa(*opts.MaxMuxingQueueSize))
	}
	if opts.MuxingQueueDataThreshold != nil {
		b.output = append(b.output, "-muxing_queue_data_threshold", strconv.FormatInt(*opts.MuxingQueueDataThreshold, 10))
	}
}

func prepareCommonArgs(opts CommonOpts) (builtCommon, *stagedOutput, error) {
	b, err := buildCommonArgs(opts)
	if err != nil {
		return b, nil, err
	}
	if opts.ReportFile == "" {
		return b, nil, nil
	}
	reportStaged, err := stagePath(opts.ReportFile, "report-file")
	if err != nil {
		return b, nil, err
	}
	b.env["FFREPORT"] = "file=" + escapeFFReport(reportStaged.path) + ":level=" + reportLogLevel(opts.LogLevel)
	return b, reportStaged, nil
}

func reportLogLevel(level string) string {
	if mapped, ok := reportLogLevels[level]; ok {
		return mapped
	}
	return "32"
}

func escapeFFReport(path string) string {
	r := strings.NewReplacer(`\`, `\\`, `:`, `\:`, `'`, `\'`, `%`, `%%`)
	return r.Replace(path)
}
