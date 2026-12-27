// Package sevenzip reads, creates, and changes local archives with 7-Zip through Nicely.
package sevenzip

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the 7-Zip commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"sevenzip create":    with(create),
		"sevenzip split":     with(split),
		"sevenzip sfx":       with(sfx),
		"sevenzip update":    with(update),
		"sevenzip delete":    with(remove),
		"sevenzip rename":    with(rename),
		"sevenzip extract":   with(extract),
		"sevenzip entry":     with(entry),
		"sevenzip list":      with(list),
		"sevenzip test":      with(test),
		"sevenzip hash":      with(hash),
		"sevenzip checksums": with(checksums),
		"sevenzip verify":    with(verify),
		"sevenzip formats":   with(formats),
		"sevenzip benchmark": with(benchmark),
	},
}

type fields = map[string]any

// answer is the data of a success, and the words of its line for a human.
// Its message has the ID sevenzip.text.<verb>, or sevenzip.text.<verb>_plan for a dry run.
type answer struct{ data, words fields }

// request is one validated call. force starts as --force, and becomes true after a yes in the terminal.
type request struct {
	provider.Call
	client *client.Client
	force  bool
	before map[string]func() error
}

func (r request) on(flag string) bool { return r.Flags[flag] == "true" }
func (r request) dry() bool           { return r.on("dry-run") }
func (r request) target(path string) client.Target {
	if path == "" {
		path = r.Args[0]
	}
	return client.Target{BeforeProbe: r.before[path], Path: path, Force: r.force, DryRun: r.dry()}
}

func (r request) number(flag string, value int) int {
	if raw, given := r.Flags[flag]; given {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return -1
		}
		return n
	}
	return value
}

func with(handle func(request) (answer, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		// The command selects its destination from the first three operands or --output.
		// Keep the original observation even when confirmation runs the handler again.
		before := map[string]func() error{}
		for _, arg := range call.Args[:min(3, len(call.Args))] {
			before[arg] = platform.WatchOutput(arg)
		}
		if output := call.Flags["output"]; output != "" {
			before[output] = platform.WatchOutput(output)
		}
		c, err := client.New(ctx, call, manifest)
		if err != nil {
			return failed(call, err)
		}
		r := request{Call: call, before: before, client: c, force: call.Flags["force"] == "true"}
		a, err := handle(r)
		var occupied *client.Error
		if errors.As(err, &occupied) && occupied.Code == contract.ConfirmationRequired && !r.dry() && !r.force {
			yes, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
			if !yes {
				return denied
			}
			r.force = true
			a, err = handle(r)
		}
		if err != nil {
			return failed(call, err)
		}
		id := "sevenzip.text." + strings.TrimPrefix(call.Path, "sevenzip ")
		if r.dry() {
			id += "_plan"
			a.data["dry_run"] = true
		}
		provider.PrintLine(call, call.Printer.T(id, a.words))
		return contract.Outcome{Data: a.data}
	}
}

func failed(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var own *client.Error
	if !errors.As(err, &own) || own.Code == contract.Runtime {
		return provider.Fail(call, contract.Runtime, "sevenzip.error.runtime", "sevenzip.hint.runtime", nil)
	}
	data := fields{"Path": provider.Display(own.Path)}
	switch own.Code {
	case contract.ConfirmationRequired:
		return provider.Fail(call, own.Code, "confirm.required", "confirm.hint", data)
	case contract.UsageInvalid:
		return provider.Fail(call, own.Code, "sevenzip.error.usage", "sevenzip.hint."+own.Hint, fields{"Value": provider.Display(i18n.Clip(own.Path))})
	}
	id := strings.ToLower(strings.TrimPrefix(string(own.Code), "SEVENZIP_"))
	return provider.Fail(call, own.Code, "sevenzip.error."+id, "sevenzip.hint."+id, data)
}

func (r request) size(n int64) string { return r.Printer.Size(n) }

func show(path string) string { return provider.Display(path) }
