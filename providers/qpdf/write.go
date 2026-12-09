package qpdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// target is one file that a command writes from one job of the client.
type target struct {
	// inputs must exist before qpdf runs.
	inputs []string
	// build returns the job that writes to path.
	build func(path string) client.Job
	// binary marks a job whose stdout holds the bytes of the output.
	binary bool
	// extra holds other paths that the job writes beside the output, each
	// a glob, which need the same consent to be replaced. globQuote makes
	// a literal path a glob.
	extra []string
	// done adds keys of a rewrite to the answer, from the reply, or returns
	// the failure of a reply that lacks them.
	done func(r client.Reply, a *written) *contract.Outcome
}

// written is the answer of a command that writes one file.
type written struct {
	Output      string `json:"output"`
	Overwrote   bool   `json:"overwrote"`
	Bytes       int64  `json:"bytes"`
	Progress    []int  `json:"progress,omitempty"`
	MemoryBytes *int64 `json:"memory_bytes,omitempty"`
}

// planned is the answer of a dry run, which starts no write.
type planned struct {
	DryRun     bool      `json:"dry_run"`
	Output     string    `json:"output,omitempty"`
	OutputDir  string    `json:"output_dir,omitempty"`
	Overwrite  bool      `json:"overwrite"`
	Version    string    `json:"qpdf_version"`
	Invocation []string  `json:"invocation"`
	Pending    []pending `json:"pending_checks"`
}

// pending is a check that only execution makes.
type pending struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// writeTo runs the write of a command whose output is the -o flag.
func writeTo(ctx context.Context, call provider.Call, t target) contract.Outcome {
	return write(ctx, call, absolute(call.Flags["output"]), t)
}

// write checks the inputs and the output, then answers a dry run. Otherwise
// it runs the job into a staging file beside the output and publishes it. A run
// without --force publishes with a hard link, which never replaces a file.
// With --force or a yes, a rename replaces the output.
func write(ctx context.Context, call provider.Call, output string, t target) contract.Outcome {
	if failure := existing(call, t.inputs...); failure != nil {
		return *failure
	}
	for _, in := range t.inputs {
		if in != "" && absolute(in) == output {
			return *usage(call, "qpdf.output.same", map[string]any{"Path": output})
		}
	}
	exists, failure := destination(call, output)
	if failure != nil {
		return *failure
	}
	var replaced []string
	if exists {
		replaced = append(replaced, output)
	}
	replaced = append(replaced, existingExtra(t.extra)...)
	replace, failure := consent(ctx, call, replaced)
	if failure != nil {
		return *failure
	}
	if on(call, "dry-run") {
		return dryRun(ctx, call, planned{Output: output, Overwrite: len(replaced) > 0, Invocation: client.Plan(t.build(output))})
	}
	stage, err := os.CreateTemp(filepath.Dir(output), ".ncly-qpdf-*"+filepath.Ext(output))
	if err != nil {
		return *local(call, err)
	}
	_ = stage.Close()
	defer func() { _ = os.Remove(stage.Name()) }()
	reply, failed := client.Exec(ctx, call, t.build(stage.Name()))
	if failed != nil {
		return *failed
	}
	if t.binary {
		if err := os.WriteFile(stage.Name(), reply.Stdout, 0o644); err != nil {
			return *local(call, err)
		}
	}
	a := written{Output: output, Overwrote: exists}
	if t.done != nil {
		if failure := t.done(reply, &a); failure != nil {
			return *failure
		}
	}
	// CreateTemp makes a file of mode 0600. An output gets the mode of a
	// file that qpdf writes itself.
	if err := os.Chmod(stage.Name(), 0o644); err != nil {
		return *local(call, err)
	}
	if failure := publish(call, stage.Name(), output, replace); failure != nil {
		return *failure
	}
	a.Bytes = size(output)
	if !call.JSON {
		_, _ = fmt.Fprintln(call.Stdout, call.Printer.T("qpdf.human.wrote", map[string]any{"Path": output}))
	}
	return contract.Outcome{Data: a, Warnings: reply.Warnings, Effect: effect(replace)}
}

// destination checks that the folder of output exists, and that output is
// no folder. It reports whether output exists.
func destination(call provider.Call, output string) (bool, *contract.Outcome) {
	if info, err := os.Stat(filepath.Dir(output)); err != nil || !info.IsDir() {
		return false, usage(call, "qpdf.output.folder", map[string]any{"Path": output, "Folder": filepath.Dir(output)})
	}
	info, err := os.Lstat(output)
	if err != nil {
		return false, nil
	}
	if info.IsDir() {
		return true, usage(call, "qpdf.output.is_folder", map[string]any{"Path": output})
	}
	return true, nil
}

// globQuote returns a glob that matches path alone, so a [, a * or a ? in
// a file name is no pattern.
func globQuote(path string) string {
	var b strings.Builder
	for _, r := range path {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// existingExtra returns each file that a glob of extra names.
func existingExtra(globs []string) []string {
	var found []string
	for _, glob := range globs {
		matches, _ := filepath.Glob(glob)
		found = append(found, matches...)
	}
	return found
}

// publish moves the staging file to output. Without replace, a hard link
// publishes it, so a file that appeared since the check stays as it was.
func publish(call provider.Call, stage, output string, replace bool) *contract.Outcome {
	if replace {
		if err := os.Rename(stage, output); err != nil {
			return local(call, err)
		}
		return nil
	}
	if err := os.Link(stage, output); err != nil {
		if os.IsExist(err) {
			return confirmation(call, []string{output})
		}
		return &contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: call.Printer.T("qpdf.output.link_failed", map[string]any{"Path": output, "Detail": err.Error()}), Hint: call.Printer.T("qpdf.output.link_failed_hint", map[string]any{"Path": output})}}}
	}
	return nil
}

// effect is the effect of a published file. A replace gives the same file
// again when it repeats. A create conflicts with its own output.
func effect(replace bool) contract.Effect {
	if replace {
		return contract.RepeatableEffect
	}
	return contract.NonRepeatableEffect
}

// size returns the bytes of a file, or 0 when it cannot be read.
func size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// local returns the RUNTIME outcome of a local file operation that failed.
var local = client.Local

// dryRun answers a dry run: the version of qpdf, which Ready checks as
// execution does, the invocation, and what only execution checks.
func dryRun(ctx context.Context, call provider.Call, p planned) contract.Outcome {
	v, failure := client.Ready(ctx, call)
	if failure != nil {
		return *failure
	}
	p.DryRun, p.Version = true, v
	p.Pending = []pending{{ID: "qpdf.run", Message: call.Printer.T("qpdf.pending.run")}}
	if !call.JSON {
		_, _ = fmt.Fprintln(call.Stdout, call.Printer.T("qpdf.human.plan", map[string]any{"Command": strings.Join(p.Invocation, " ")}))
	}
	return contract.Outcome{Data: p}
}
