package handbrake

import (
	"errors"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/handbrake/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call           provider.Call
	input          string
	queueFile      string
	outputs        []string
	singleOut      bool
	conflict       bool
	allowOverwrite bool
	err            error
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func newRequest(call provider.Call) *request {
	r := &request{call: call}
	r.validateNUL()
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

func (r *request) float(name string) *float64 {
	value, given := r.call.Flags[name]
	if !given {
		return nil
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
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

func (r *request) checkOutputs() {
	if len(r.outputs) == 0 {
		r.invalid("output", "required")
		return
	}
	for _, out := range r.outputs {
		r.reject(client.ValidateOutputFile(out, "output"))
		if r.input != "" {
			r.reject(client.ValidateDistinctPaths(r.input, out, "output"))
		}
		if r.err != nil {
			return
		}
		if r.existingOutput(out) {
			r.conflict = true
		}
	}
}

func (r *request) existingOutput(path string) bool {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false
	case err != nil || info.IsDir():
		r.invalid("output", "output_directory")
		return false
	default:
		return true
	}
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "handbrake.execute", Message: p.T("handbrake.pending.execute")}}
	if r.call.Path == "handbrake preset write" {
		check := pendingCheck{ID: "publication.link", Message: p.T("handbrake.pending.link")}
		if _, err := os.Stat(r.outputs[0]); err == nil {
			check = pendingCheck{ID: "publication.rename", Message: p.T("handbrake.pending.rename")}
		}
		pending = append(pending, check)
	}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "handbrake.confirm", Message: p.T("handbrake.pending.confirm")})
	}
	data := fields{
		"dry_run":               true,
		"pending_checks":        pending,
		"confirmation_required": r.confirmationNeeded(),
	}
	if r.input != "" {
		data["input"] = r.input
	}
	if r.queueFile != "" {
		data["queue_file"] = r.queueFile
		data["outputs"] = r.outputs
	} else if r.singleOut && len(r.outputs) > 0 {
		data["output"] = r.outputs[0]
	}
	for _, out := range r.outputs {
		r.print(p.T("handbrake.text.planned", fields{"Path": display(out)}))
	}
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: data}
}
