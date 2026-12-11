package autoeditor

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type outputKind uint8

const (
	outputNone outputKind = iota
	outputSingle
	outputClipSeq
)

const (
	defaultCommandTimeout = 5 * time.Minute
	maxCommandTimeout     = 24 * time.Hour
	maxCommandTimeoutSecs = float64(24 * 3600)
)

type request struct {
	call            provider.Call
	writes          bool
	programs        []string
	inputs          []string
	files           []checkedFile
	distinctFiles   []string
	output          string
	outKind         outputKind
	needMediaExt    bool
	requiredExt     string
	exportFormat    string
	checkSidecars   bool
	sidecarTargets  []string
	existingClips   []string
	staleCandidates []string
	change          string
	dryRunExtra     fields
	dryRunPending   []pendingCheck
	err             error
}

type checkedFile struct {
	path, field string
	executable  bool
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func newRequest(call provider.Call, writes bool) *request {
	r := &request{
		call:     call,
		writes:   writes,
		programs: []string{"auto-editor"},
	}
	r.validateArguments()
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

func (r *request) primaryInput() string {
	if len(r.inputs) > 0 {
		return r.inputs[0]
	}
	if len(r.files) > 0 {
		return r.files[0].path
	}
	return r.arg(0)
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

func (r *request) duration(name string, fallback time.Duration) time.Duration {
	value, given := r.call.Flags[name]
	if !given || value == "" {
		return fallback
	}
	if d, err := time.ParseDuration(value); err == nil {
		if d <= 0 || d > maxCommandTimeout {
			r.invalid(name, "timeout")
			return 0
		}
		return d
	}
	secs, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(secs) || math.IsInf(secs, 0) || secs <= 0 || secs > maxCommandTimeoutSecs {
		r.invalid(name, "timeout")
		return 0
	}
	return time.Duration(secs * float64(time.Second))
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

func (r *request) needInputs() []string {
	if len(r.call.Args) == 0 {
		r.invalid("input", "required")
		return nil
	}
	r.inputs = append([]string(nil), r.call.Args...)
	for _, path := range r.inputs {
		r.needFile(path, "input")
	}
	r.distinctFiles = append(r.distinctFiles, r.inputs...)
	return r.inputs
}

func (r *request) needSingleInput() string {
	path := r.arg(0)
	if path == "" {
		r.invalid("input", "required")
		return ""
	}
	r.inputs = []string{path}
	r.needFile(path, "input")
	r.distinctFiles = append(r.distinctFiles, path)
	return path
}

func (r *request) needFile(path, field string) {
	if path == "" {
		r.invalid(field, "required")
		return
	}
	r.files = append(r.files, checkedFile{path: path, field: field})
}

func (r *request) needExecutable(path, field string) {
	if path == "" {
		return
	}
	r.files = append(r.files, checkedFile{path: path, field: field, executable: true})
}

func (r *request) checkFiles() {
	for _, f := range r.files {
		if r.err != nil {
			return
		}
		if f.executable {
			r.reject(client.ValidateExecutableFile(f.path, f.field))
		} else {
			r.reject(client.ValidateInputFile(f.path, f.field))
		}
	}
}

func (r *request) checkOutput() {
	if r.outKind == outputNone {
		return
	}
	if r.output == "" {
		r.invalid("output", "required")
		return
	}
	target, err := client.ResolveOutputTarget(r.output, "output")
	if err != nil {
		r.reject(err)
		return
	}
	if r.needMediaExt {
		ext := filepath.Ext(target.Base)
		if ext == "" {
			r.invalid("output", "extension")
			return
		}
		if client.IsExportExt(ext) {
			r.invalid("output", "media_extension")
			return
		}
	}
	if r.requiredExt != "" && strings.ToLower(filepath.Ext(target.Base)) != r.requiredExt {
		r.reject(&client.UsageError{
			Name:     "output",
			HintKey:  "export_extension",
			HintData: fields{"Ext": r.requiredExt, "Format": r.exportFormat},
			Reason:   "output extension must match export format",
		})
		return
	}
	var sidecarExts []string
	if r.checkSidecars {
		sidecarExts = client.ActiveSidecarExts(r.inputs)
		r.sidecarTargets = client.SidecarTargetPaths(target, sidecarExts)
	}
	if r.outKind == outputClipSeq {
		if len(r.inputs) > 0 {
			r.reject(client.ValidateClipSequenceGuards(r.inputs[0], target, sidecarExts))
		}
		if r.err != nil {
			return
		}
		staleCandidates, err := client.ContiguousClipSequence(target)
		if err != nil {
			r.reject(err)
			return
		}
		r.staleCandidates = staleCandidates
		existingClips, err := client.ExistingClipSequence(target)
		if err != nil {
			r.reject(err)
			return
		}
		r.existingClips = existingClips
		conflict, err := client.ClipSequenceConflicts(target, sidecarExts)
		if err != nil {
			r.reject(err)
			return
		}
		if len(r.staleCandidates) > 0 && r.change == "" {
			r.change = "autoeditor.confirm.clip_sequence"
		} else if conflict && r.change == "" {
			r.change = "autoeditor.confirm.overwrite"
		}
		return
	}
	for _, path := range r.distinctFiles {
		r.reject(client.ValidateDistinctFromTarget(path, target, "output"))
	}
	if r.checkSidecars {
		r.reject(client.ValidateSidecarGuards(r.inputs, target, sidecarExts))
	}
	if r.err != nil {
		return
	}
	conflict, err := client.OutputExists(target, "output")
	if err != nil {
		r.reject(err)
		return
	}
	for _, scPath := range r.sidecarTargets {
		scTarget, err := client.ResolveOutputTarget(scPath, "output")
		if err != nil {
			r.reject(err)
			return
		}
		scExists, err := client.OutputExists(scTarget, "output")
		if err != nil {
			r.reject(err)
			return
		}
		conflict = conflict || scExists
	}
	if conflict && r.change == "" {
		r.change = "autoeditor.confirm.overwrite"
	}
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "autoeditor.execute", Message: p.T("autoeditor.pending.execute")}}
	pending = append(pending, r.dryRunPending...)
	if len(r.sidecarTargets) > 0 {
		pending = append(pending, pendingCheck{ID: "autoeditor.sidecars", Message: p.T("autoeditor.pending.sidecars")})
	}
	if len(r.staleCandidates) > 0 {
		pending = append(pending, pendingCheck{ID: "autoeditor.stale_clips", Message: p.T("autoeditor.pending.stale_clips")})
	}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "autoeditor.confirm", Message: p.T("autoeditor.pending.confirm")})
	}
	if r.output != "" {
		r.print(p.T("autoeditor.text.planned", fields{"Path": display(r.output)}))
	} else {
		r.print(p.T("autoeditor.text.planned_cache_clear"))
	}
	for _, check := range pending {
		r.print(check.Message)
	}
	data := fields{
		"dry_run":               true,
		"pending_checks":        pending,
		"confirmation_required": r.confirmationNeeded(),
	}
	for key, value := range r.dryRunExtra {
		data[key] = value
	}
	if r.output != "" {
		data["output"] = r.output
	}
	if len(r.sidecarTargets) > 0 {
		data["sidecars"] = r.sidecarTargets
	}
	if len(r.existingClips) > 0 {
		data["existing_files"] = r.existingClips
	}
	return contract.Outcome{Data: data}
}
