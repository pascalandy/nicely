package mpv

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/mpv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call           provider.Call
	input          string
	output         string
	frameFormat    string
	isDirOutput    bool
	optionalOutput bool
	isSocketOutput bool
	change         string
	conflict       bool
	confirmed      bool
	err            error
}

func newRequest(call provider.Call, writes bool) *request {
	r := &request{call: call}
	r.validateNUL()
	if writes && call.Path != "mpv play" {
		r.input = r.arg(0)
		r.output = r.arg(1)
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
func (r *request) forceAuthorized() bool     { return r.is("force") || r.confirmed }
func (r *request) list(name string) []string { return r.call.Lists[name] }

func (r *request) integer(name string) *int {
	value, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		r.invalid(name, "integer")
		return nil
	}
	return &n
}

func (r *request) number(name string) *float64 {
	value, given := r.call.Flags[name]
	if !given {
		return nil
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		r.invalid(name, "number")
		return nil
	}
	return &v
}

func (r *request) reject(err error) {
	if r.err == nil && err != nil {
		r.err = err
	}
}

func (r *request) invalid(name, hint string) {
	r.reject(&client.UsageError{Name: name, HintKey: hint})
}

func (r *request) validateNUL() {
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

func (r *request) commonOpts() client.CommonOpts {
	return client.CommonOpts{
		MsgLevel:    r.flag("msg-level"),
		HTTPHeaders: r.list("http-header"),
	}
}

func (r *request) trackOpts() client.TrackOpts {
	return client.TrackOpts{
		Vid:      r.flag("vid"),
		Aid:      r.flag("aid"),
		Sid:      r.flag("sid"),
		Alang:    r.flag("alang"),
		Slang:    r.flag("slang"),
		SubFiles: r.list("sub-file"),
	}
}

func (r *request) rangeOpts() client.RangeOpts {
	return client.RangeOpts{
		Start:  r.flag("start"),
		End:    r.flag("end"),
		Length: r.flag("length"),
		Frames: r.integer("frames"),
	}
}

func (r *request) filterOpts() client.FilterOpts {
	return client.FilterOpts{
		VideoFilters: r.list("vf"),
		AudioFilters: r.list("af"),
		Speed:        r.number("speed"),
		SwsAllowZimg: r.flag("sws-allow-zimg"),
	}
}

func (r *request) rawVideoOpts() client.RawVideoOpts {
	return client.RawVideoOpts{
		Demuxer: r.flag("demuxer"),
		Width:   r.integer("rawvideo-width"),
		Height:  r.integer("rawvideo-height"),
		Format:  r.flag("rawvideo-format"),
		FPS:     r.number("rawvideo-fps"),
	}
}

func (r *request) checkOutput() {
	if r.optionalOutput && r.output == "" {
		return
	}
	if r.isSocketOutput {
		r.reject(client.ValidateIPCServer(r.output, "ipc-server"))
		if r.err != nil {
			return
		}
		if client.IPCServerExists(r.output) {
			r.conflict = true
			if r.change == "" {
				r.change = "mpv.confirm.ipc_socket"
			}
		}
		return
	}
	if r.isDirOutput {
		r.reject(client.ValidateOutputDir(r.output, "outdir"))
		if r.err != nil {
			return
		}
		if r.framesExist(r.output, r.frameFormat) {
			r.conflict = true
			if r.change == "" {
				r.change = "mpv.confirm.frames"
			}
		}
		return
	}
	r.reject(client.ValidateOutputFile(r.output, "output"))
	r.reject(client.ValidateDistinctPaths(r.input, r.output, "output"))
	if r.err != nil {
		return
	}
	info, err := os.Lstat(r.output)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil || info.IsDir():
		r.invalid("output", "output_file")
	default:
		r.conflict = true
		if r.change == "" {
			r.change = "mpv.confirm.overwrite"
		}
	}
}

func (r *request) framesExist(dir, format string) bool {
	if limit := r.integer("frames"); limit != nil {
		names, err := client.ExistingFrames(dir, format, *limit)
		if err != nil {
			r.invalid("outdir", "output_dir")
			return false
		}
		for _, name := range names {
			r.reject(client.ValidateDistinctPaths(r.input, name, "outdir"))
		}
		return len(names) > 0
	}
	// Without a count this is only a confirmation prediction. The staged
	// images determine which paths must be distinct from the input.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && client.ListedFrame(dir, entry.Name(), format) {
			return true
		}
	}
	return false
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "mpv.execute", Message: p.T("mpv.pending.execute")}}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "mpv.confirm", Message: p.T("mpv.pending.confirm")})
	}
	r.print(p.T("mpv.text.planned", fields{"Path": display(r.output)}))
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: fields{
		"dry_run":               true,
		"pending_checks":        pending,
		"input":                 r.input,
		"output":                r.output,
		"confirmation_required": r.confirmationNeeded(),
	}}
}
