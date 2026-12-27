package ffmpeg

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call       provider.Call
	common     client.CommonOpts
	input      string
	output     string
	extraOuts  []outputFile
	files      []inputFile
	change     string
	conflict   bool
	framePat   bool
	outputDir  bool
	noPosInput bool
	confirmed  bool
	err        error
}

func (r *request) forceAuthorized() bool {
	return r.is("force") || r.confirmed
}

type inputFile struct {
	path, field string
}

type outputFile struct {
	path, field string
}

func newRequest(call provider.Call, writes bool) *request {
	r := &request{call: call}
	r.validateArguments()
	r.common = r.commonOptions()
	if writes && r.common.ReportFile != "" {
		r.addOutput(r.common.ReportFile, "report-file")
	}
	return r
}

func (r *request) arg(index int) string {
	if index < len(r.call.Args) {
		return r.call.Args[index]
	}
	return ""
}

func (r *request) flag(name string) string   { return r.call.Flags[name] }
func (r *request) is(name string) bool       { return r.flag(name) == "true" }
func (r *request) list(name string) []string { return r.call.Lists[name] }

func (r *request) optBool(name string) *bool {
	v, given := r.call.Flags[name]
	if !given {
		return nil
	}
	b := v == "true"
	return &b
}

func (r *request) integer(name string) *int {
	v, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.invalid(name, "integer")
		return nil
	}
	return &n
}

func (r *request) int64Flag(name string) *int64 {
	v, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		r.invalid(name, "integer")
		return nil
	}
	return &n
}

func (r *request) floatFlag(name string) *float64 {
	v, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		r.invalid(name, "number")
		return nil
	}
	return &n
}

func (r *request) reject(err error) {
	if r.err == nil {
		r.err = err
	}
}

func (r *request) invalid(name, hint string) {
	r.reject(&client.UsageError{Name: name, HintKey: hint})
}

func (r *request) validateArguments() {
	for _, arg := range r.call.Args {
		if strings.IndexByte(arg, 0) >= 0 {
			r.invalid("", "nul")
		}
	}
	for name, value := range r.call.Flags {
		if strings.IndexByte(value, 0) >= 0 {
			r.invalid(name, "nul")
		}
	}
	for name, values := range r.call.Lists {
		for _, value := range values {
			if strings.IndexByte(value, 0) >= 0 {
				r.invalid(name, "nul")
			}
		}
	}
}

func (r *request) commonOptions() client.CommonOpts {
	opts := client.CommonOpts{
		LogLevel:                 r.flag("log-level"),
		LogRepeat:                r.is("log-repeat"),
		LogLevelPrefix:           r.is("log-level-prefix"),
		Stats:                    r.is("stats"),
		StatsPeriod:              r.flag("stats-period"),
		Progress:                 r.is("progress"),
		ReportFile:               r.flag("report-file"),
		Benchmark:                r.is("benchmark"),
		BenchmarkAll:             r.is("benchmark-all"),
		MaxAlloc:                 r.int64Flag("max-alloc"),
		CPUFlags:                 r.flag("cpu-flags"),
		CPUCount:                 r.integer("cpu-count"),
		TimeLimit:                r.integer("time-limit"),
		IgnoreUnknown:            r.is("ignore-unknown"),
		CopyUnknown:              r.is("copy-unknown"),
		RecastMedia:              r.is("recast-media"),
		FindStreamInfo:           r.optBool("find-stream-info"),
		FilterThreads:            r.integer("filter-threads"),
		FilterBufferedFrames:     r.integer("filter-buffered-frames"),
		FilterComplexThreads:     r.integer("filter-complex-threads"),
		AutoConversionFilters:    r.optBool("auto-conversion-filters"),
		ReinitFilter:             r.integer("reinit-filter"),
		DropChanged:              r.integer("drop-changed"),
		Discard:                  r.flag("discard"),
		CopyTS:                   r.is("copy-ts"),
		StartAtZero:              r.is("start-at-zero"),
		CopyTB:                   r.integer("copy-tb"),
		DTSDeltaThreshold:        r.floatFlag("dts-delta-threshold"),
		DTSErrorThreshold:        r.floatFlag("dts-error-threshold"),
		FrameDropThreshold:       r.floatFlag("frame-drop-threshold"),
		CopyInKF:                 r.is("copy-inkf"),
		CopyPriorSS:              r.integer("copy-prior-ss"),
		TimeBase:                 r.flag("time-base"),
		EncTimeBase:              r.flag("enc-time-base"),
		ThreadQueueSize:          r.integer("thread-queue-size"),
		MuxDelay:                 r.floatFlag("mux-delay"),
		MuxPreload:               r.floatFlag("mux-preload"),
		MaxMuxingQueueSize:       r.integer("max-muxing-queue-size"),
		MuxingQueueDataThreshold: r.int64Flag("muxing-queue-data-threshold"),
		ReadRate:                 r.floatFlag("read-rate"),
		ReadRateInitialBurst:     r.floatFlag("read-rate-initial-burst"),
		ReadRateCatchup:          r.floatFlag("read-rate-catchup"),
		InitHWDevice:             r.flag("init-hw-device"),
		FilterHWDevice:           r.flag("filter-hw-device"),
		HWAccel:                  r.flag("hwaccel"),
		HWAccelDevice:            r.flag("hwaccel-device"),
		HWAccelOutputFormat:      r.flag("hwaccel-output-format"),
		VAAPIDevice:              r.flag("vaapi-device"),
		QSVDevice:                r.flag("qsv-device"),
	}
	r.reject(client.ValidateCommonOpts(opts))
	return opts
}

func (r *request) setIO() (string, string) {
	r.input = r.arg(0)
	r.output = r.arg(1)
	r.needFile(r.input, "input")
	return r.input, r.output
}

func (r *request) setOutputOnly() string {
	r.noPosInput = true
	r.output = r.arg(0)
	return r.output
}

func (r *request) needFile(path, field string) {
	if path == "" {
		r.invalid(field, "required")
		return
	}
	r.files = append(r.files, inputFile{path, field})
}

func (r *request) addOutput(path, field string) {
	if path != "" {
		r.extraOuts = append(r.extraOuts, outputFile{path, field})
	}
}

func (r *request) checkFiles() {
	for _, file := range r.files {
		if r.err != nil {
			return
		}
		r.reject(client.ValidateInputFile(file.path, file.field))
	}
}

func (r *request) checkOutput() {
	if r.output == "" {
		r.invalid("output", "required")
		return
	}
	if r.outputDir {
		r.checkDirOutput()
		return
	}
	if r.framePat && client.IsPattern(r.output) {
		r.checkPatternOutput()
	} else {
		r.reject(client.ValidateOutputFile(r.output, "output"))
		for _, in := range r.files {
			r.reject(client.ValidateDistinctPaths(in.path, r.output, "output"))
		}
	}
	if r.err != nil {
		return
	}
	conflict := false
	if r.framePat && client.IsPattern(r.output) {
		matches, err := client.PlannedFrames(r.output, r.integer("frames"))
		if err != nil {
			r.invalid("output", "output_directory")
			return
		}
		conflict = len(matches) > 0
	} else {
		conflict = r.existingOutput(r.output, "output")
	}
	for i, out := range r.extraOuts {
		r.reject(client.ValidateOutputFile(out.path, out.field))
		if !r.framePat || !client.IsPattern(r.output) {
			r.reject(client.ValidateDistinctPaths(r.output, out.path, out.field))
		}
		for _, in := range r.files {
			r.reject(client.ValidateDistinctPaths(in.path, out.path, out.field))
		}
		for j := i + 1; j < len(r.extraOuts); j++ {
			r.reject(client.ValidateDistinctPaths(out.path, r.extraOuts[j].path, r.extraOuts[j].field))
		}
		conflict = r.existingOutput(out.path, out.field) || conflict
	}
	r.conflict = conflict
	if conflict && r.change == "" {
		r.change = "ffmpeg.confirm.overwrite"
	}
}

func (r *request) checkDirOutput() {
	info, err := os.Stat(r.output)
	if err != nil || !info.IsDir() {
		r.invalid("output", "output_directory")
		return
	}
	entries, err := os.ReadDir(r.output)
	if err != nil {
		r.invalid("output", "output_directory")
		return
	}
	if len(entries) > 0 {
		r.conflict = true
		if r.change == "" {
			r.change = "ffmpeg.confirm.overwrite"
		}
	}
}

func (r *request) checkPatternOutput() {
	r.reject(client.ValidateFramePattern(r.output, "output"))
	if r.err != nil {
		return
	}
	dir := client.PatternDir(r.output)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		r.invalid("output", "output_directory")
		return
	}
	if r.input != "" {
		r.reject(client.CheckFrameInputs(r.input, r.output, r.integer("frames")))
	}
}

func (r *request) existingOutput(path, field string) bool {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false
	case err != nil || info.IsDir():
		r.invalid(field, "output_directory")
		return false
	default:
		return true
	}
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "ffmpeg.execute", Message: p.T("ffmpeg.pending.execute")}}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "ffmpeg.confirm", Message: p.T("ffmpeg.pending.confirm")})
	}
	r.print(p.T("ffmpeg.text.planned", fields{"Path": display(r.output)}))
	data := fields{
		"dry_run":               true,
		"pending_checks":        pending,
		"output":                r.output,
		"confirmation_required": r.confirmationNeeded(),
	}
	if r.input != "" {
		data["input"] = r.input
	}
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: data}
}
