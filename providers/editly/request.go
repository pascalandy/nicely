package editly

import (
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/editly/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call      provider.Call
	common    client.CommonOpts
	target    client.OutputTarget
	specPath  string
	clipCount int
	network   bool
	fast      bool
	err       error
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func newRequest(call provider.Call) *request {
	r := &request{call: call}
	r.validateArguments()
	if r.err != nil {
		return r
	}
	r.common = r.commonOptions()
	return r
}

func (r *request) arg(index int) string {
	if index < len(r.call.Args) {
		return r.call.Args[index]
	}
	return ""
}

func (r *request) flag(name string) string { return r.call.Flags[name] }
func (r *request) is(name string) bool     { return r.flag(name) == "true" }

func (r *request) reject(err error) {
	if r.err == nil && err != nil {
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
			return
		}
	}
	for name, value := range r.call.Flags {
		if strings.IndexByte(value, 0) >= 0 {
			r.invalid(name, "nul")
			return
		}
	}
	for name, values := range r.call.Lists {
		for _, value := range values {
			if strings.IndexByte(value, 0) >= 0 {
				r.invalid(name, "nul")
				return
			}
		}
	}
}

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
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		r.invalid(name, "number")
		return nil
	}
	return &f
}

func (r *request) timeout() time.Duration {
	value, given := r.call.Flags["timeout"]
	if !given || value == "" {
		return client.DefaultTimeout
	}
	if secs, err := strconv.ParseFloat(value, 64); err == nil {
		d := time.Duration(secs * float64(time.Second))
		if d <= 0 || d > client.MaxTimeout {
			r.invalid("timeout", "timeout")
			return 0
		}
		return d
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 || d > client.MaxTimeout {
		r.invalid("timeout", "timeout")
		return 0
	}
	return d
}

func (r *request) commonOptions() client.CommonOpts {
	opts := client.CommonOpts{
		TransitionName:      r.flag("transition-name"),
		TransitionDuration:  r.number("transition-duration"),
		ClipDuration:        r.number("clip-duration"),
		Width:               r.integer("width"),
		Height:              r.integer("height"),
		FPS:                 r.number("fps"),
		FontPath:            r.flag("font-path"),
		AudioFilePath:       r.flag("audio-file-path"),
		LoopAudio:           r.is("loop-audio"),
		KeepSourceAudio:     r.is("keep-source-audio"),
		OutputVolume:        r.flag("output-volume"),
		AllowRemoteRequests: r.is("allow-remote-requests"),
		Fast:                r.is("fast"),
		Verbose:             r.is("editly-verbose"),
		Timeout:             r.timeout(),
	}
	if r.err != nil {
		return opts
	}
	r.reject(client.ValidateCommonOpts(opts))
	return opts
}

func (r *request) resolveAndCheckOutput(outPath string, inputs []string) {
	target, err := client.ResolveOutputTarget(outPath, "output")
	if err != nil {
		r.reject(err)
		return
	}
	for _, input := range inputs {
		if err := client.ValidateDistinctPaths(input, target, "output"); err != nil {
			r.reject(err)
			return
		}
	}
	r.target = target
}

func (r *request) confirmationNeeded() bool {
	return (r.target.RawExists || r.target.ResolvedExists) && !r.is("force")
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "editly.execute", Message: p.T("editly.pending.execute")}}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "editly.confirm", Message: p.T("editly.pending.confirm")})
	}
	if r.network {
		pending = append(pending, pendingCheck{ID: "editly.remote", Message: p.T("editly.pending.remote")})
	}
	format := strings.TrimPrefix(strings.ToLower(r.target.Ext), ".")
	r.print(p.T("editly.text.planned", fields{"Path": display(r.target.Raw), "Format": format}))
	for _, check := range pending {
		r.print(check.Message)
	}
	data := fields{
		"dry_run":               true,
		"pending_checks":        pending,
		"output":                r.target.Raw,
		"resolved_output":       r.target.Resolved,
		"format":                format,
		"confirmation_required": r.confirmationNeeded(),
		"network":               r.network,
		"fast":                  r.fast,
	}
	if r.specPath != "" {
		data["spec"] = r.specPath
	} else {
		data["clip_count"] = r.clipCount
	}
	return contract.Outcome{Data: data}
}
