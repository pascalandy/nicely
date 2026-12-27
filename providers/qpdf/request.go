package qpdf

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

type request struct {
	call         provider.Call
	common       client.CommonOpts
	input        string
	output       string
	pass1        string
	files        []inputFile
	change       string
	conflict     bool
	replaceInput bool
	split        bool
	streams      string
	err          error
}

type inputFile struct {
	path, field string
}

func newRequest(call provider.Call, writes bool) *request {
	r := &request{call: call}
	r.common = r.commonOptions()
	r.validateArguments()
	if writes && r.is("empty") {
		r.output = r.arg(0)
		if len(call.Args) > 1 {
			r.invalid("empty", "empty")
		}
		return r
	}
	r.input = r.arg(0)
	r.needFile(r.input, "input")
	if writes {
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
func (r *request) list(name string) []string { return r.call.Lists[name] }

func (r *request) pick(name, fallback string) string {
	if value := r.flag(name); value != "" {
		return value
	}
	return fallback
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

func (r *request) int64(name string) *int64 {
	value, given := r.call.Flags[name]
	if !given {
		return nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		r.invalid(name, "integer")
		return nil
	}
	return &n
}

func (r *request) number(name string, fallback int) int {
	if n := r.integer(name); n != nil {
		return *n
	}
	return fallback
}

func (r *request) optional(name string, validate func(string) error) string {
	value, given := r.call.Flags[name]
	if given {
		r.reject(validate(value))
	}
	return value
}

func (r *request) reject(err error) {
	if r.err == nil {
		r.err = err
	}
}

func (r *request) invalid(name, hint string) {
	r.reject(&client.UsageError{Name: name, HintKey: hint})
}

func (r *request) nonNegative(name string, n *int) *int {
	if n != nil && *n < 0 {
		r.invalid(name, "non_negative")
	}
	return n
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
		PasswordFile:             r.flag("password-file"),
		PasswordMode:             r.flag("password-mode"),
		PasswordAsHex:            r.is("password-as-hex"),
		SuppressPasswordRecovery: r.is("suppress-password-recovery"),
		SuppressRecovery:         r.is("suppress-recovery"),
		IgnoreXrefStreams:        r.is("ignore-xref-streams"),
		AllowWeakCrypto:          r.is("allow-weak-crypto"),
		KeepFilesOpen:            r.flag("keep-files-open"),
		KeepFilesOpenThreshold:   r.integer("keep-files-open-threshold"),
		DeterministicID:          r.is("deterministic-id"),
		StaticID:                 r.is("static-id"),
		ReportMemoryUsage:        r.is("report-memory-usage"),
		NoWarn:                   r.is("no-warn"),
		WarningExit0:             r.is("warning-exit-0"),
		Progress:                 r.is("progress"),
		Verbose:                  r.is("qpdf-verbose"),
		Global: &client.GlobalLimits{
			NoDefaultLimits:               r.is("no-default-limits"),
			MaxStreamFilters:              r.integer("max-stream-filters"),
			ParserMaxContainerSize:        r.int64("parser-max-container-size"),
			ParserMaxContainerSizeDamaged: r.int64("parser-max-container-size-damaged"),
			ParserMaxErrors:               r.integer("parser-max-errors"),
			ParserMaxNesting:              r.integer("parser-max-nesting"),
		},
	}
	_, err := client.BuildCommonArgs(opts)
	r.reject(err)
	r.passwordFile(opts.PasswordFile, "password-file")
	if opts.PasswordAsHex && opts.PasswordFile == "" {
		r.invalid("password-as-hex", "password_hex")
	}
	return opts
}

func (r *request) needFile(path, field string) {
	if path == "" {
		r.invalid(field, "required")
		return
	}
	r.files = append(r.files, inputFile{path, field})
}

func (r *request) passwordFile(path, field string) {
	if path == "-" {
		r.invalid(field, "password_file")
	} else if path != "" {
		r.needFile(path, field)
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
	r.reject(client.ValidateOutputFile(r.output, "output"))
	if !r.replaceInput {
		r.reject(client.ValidateDistinctPaths(r.input, r.output, "output"))
	}
	if r.err != nil {
		return
	}
	if r.split && strings.Contains("/"+outputDir(r.output), "/%d/") {
		r.invalid("output", "split_pattern")
		return
	}
	if r.split {
		r.reject(client.ValidateOutputPattern(r.input, r.output, "output", client.ListedSplit(outputDir(r.output))))
	}
	if r.streams != "" && r.outputDirectory(r.streams, "stream-prefix") {
		r.reject(client.ValidateOutputPattern(r.input, r.streams, "stream-prefix", r.listedStream))
	}
	if r.err != nil {
		return
	}
	conflict := r.existingOutput(r.output, "output")
	if r.pass1 != "" {
		r.reject(client.ValidateOutputFile(r.pass1, "pass1-output"))
		r.reject(client.ValidateDistinctPaths(r.input, r.pass1, "pass1-output"))
		r.reject(client.ValidateDistinctPaths(r.output, r.pass1, "pass1-output"))
		conflict = r.existingOutput(r.pass1, "pass1-output") || conflict
	}
	if r.split {
		conflict = r.patternExists(r.output, "output", client.ListedSplit(outputDir(r.output))) || conflict
	}
	if r.streams != "" {
		conflict = r.patternExists(r.streams, "stream-prefix", r.listedStream) || conflict
	}
	r.conflict = conflict
	if conflict && r.change == "" {
		r.change = "qpdf.confirm.overwrite"
	}
}

func (r *request) outputDirectory(path, field string) bool {
	info, err := os.Stat(outputDir(path))
	if err != nil || !info.IsDir() {
		r.invalid(field, "output_directory")
		return false
	}
	return true
}

// outputDir preserves parent components that the filesystem resolves through symlinks.
func outputDir(path string) string {
	dir, _ := filepath.Split(path)
	if dir == "" {
		return "."
	}
	return dir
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

func (r *request) patternExists(path, field string, matches func(string, string) bool) bool {
	dir, base := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		r.invalid(field, "output_directory")
		return false
	}
	for _, entry := range entries {
		if matches(base, entry.Name()) {
			return true
		}
	}
	return false
}

func (r *request) listedStream(prefix, name string) bool {
	return platform.MatchesGenerated(outputDir(r.streams), name, prefix+"-", "", func(candidate string) bool { return matchesStreamOutput(prefix, candidate) })
}

func matchesStreamOutput(prefix, name string) bool {
	n, found := strings.CutPrefix(name, prefix+"-")
	return found && positive(n)
}

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func (r *request) dryRun() contract.Outcome {
	p := r.call.Printer
	pending := []pendingCheck{{ID: "qpdf.execute", Message: p.T("qpdf.pending.execute")}}
	if r.confirmationNeeded() {
		pending = append(pending, pendingCheck{ID: "qpdf.confirm", Message: p.T("qpdf.pending.confirm")})
	}
	if r.replaceInput {
		pending = append(pending, pendingCheck{ID: "qpdf.backup", Message: p.T("qpdf.pending.backup")})
	}
	r.print(p.T("qpdf.text.planned", fields{"Path": display(r.output)}))
	data := fields{
		"dry_run": true, "pending_checks": pending, "input": r.input, "output": r.output,
		"confirmation_required": r.confirmationNeeded(),
	}
	if r.pass1 != "" {
		data["pass1_output"] = r.pass1
		r.print(p.T("qpdf.text.planned", fields{"Path": display(r.pass1)}))
	}
	for _, check := range pending {
		r.print(check.Message)
	}
	return contract.Outcome{Data: data}
}
