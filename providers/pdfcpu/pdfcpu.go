// Package pdfcpu inspects, edits, assembles, and protects local PDF files with pdfcpu through Nicely.
package pdfcpu

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/pdfcpu/client"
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

// Provider registers the pdfcpu commands and their catalogs.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

func handlers() map[string]provider.Handler {
	all := map[string]provider.Handler{}
	for _, group := range []map[string]handler{reads, edits, writes} {
		for path, handle := range group {
			all["pdfcpu "+path] = with(handle)
		}
	}
	return all
}

type fields = map[string]any

// answer is the data of a success, with the message and the words of its line for a human.
type answer struct {
	data  fields
	text  string
	words fields
}

// request is one validated call. force starts as --force, and becomes true after a yes in the terminal.
type request struct {
	provider.Call
	client *client.Client
	force  bool
	before map[string]func() error
}

type handler func(request) (answer, error)

func (r request) on(flag string) bool { return r.Flags[flag] == "true" }
func (r request) dry() bool           { return r.on("dry-run") }
func (r request) target(path string) client.Target {
	t := client.NewTarget(path, r.force, r.dry())
	t.BeforeProbe = r.before[path]
	return t
}

// edit describes a call whose first two arguments are the source and the output.
func (r request) edit() client.Edit {
	return client.Edit{Target: r.target(r.Args[1]), Source: r.Args[0], Pages: r.Flags["pages"], Layout: r.Flags["layout"]}
}

// number reads an integer that the parser already checked.
func number(text string) int {
	n, err := strconv.Atoi(text)
	if err != nil {
		return -1
	}
	return n
}

func with(handle handler) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		if pages, given := call.Flags["pages"]; given && pages == "" {
			return failed(call, &client.Error{Code: contract.UsageInvalid, Hint: "pages"})
		}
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
		defer c.Close()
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
		provider.PrintLine(call, call.Printer.T("pdfcpu.text."+a.text, a.words))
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
		return provider.Fail(call, contract.Runtime, "pdfcpu.error.runtime", "pdfcpu.hint.runtime", nil)
	}
	data := fields{"Path": provider.Display(i18n.Clip(own.Path))}
	switch own.Code {
	case contract.ConfirmationRequired:
		return provider.Fail(call, own.Code, "confirm.required", "confirm.hint", data)
	case contract.UsageInvalid:
		return provider.Fail(call, own.Code, "pdfcpu.error.usage", "pdfcpu.hint."+own.Hint, data)
	}
	id := strings.ToLower(strings.TrimPrefix(string(own.Code), "PDFCPU_"))
	return provider.Fail(call, own.Code, "pdfcpu.error."+id, "pdfcpu.hint."+id, data)
}

func show(path string) string { return provider.Display(path) }

// file builds the answer of a command that writes one file.
func (r request) file(w client.Written, err error) (answer, error) {
	if err != nil {
		return answer{}, err
	}
	data := fields{"output": w.Output}
	for name, value := range w.Facts {
		data[name] = value
	}
	words := fields{"Output": show(w.Output), "Size": r.Printer.Size(w.Bytes), "Pages": w.Doc.Info.Pages}
	text := "json"
	if w.Doc.Info.Pages > 0 {
		text = "pdf"
		data["pages"], data["page_width"], data["page_height"] = w.Doc.Info.Pages, w.First.Width, w.First.Height
		data["encrypted"], data["source_repaired"] = w.Doc.Info.Encrypted, w.Before.Repaired
		data["breaks_signatures"] = w.Before.Info.Signatures
	}
	if !r.dry() {
		data["bytes_written"] = w.Bytes
		return answer{data, text, words}, nil
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, w.Overwrite, provider.PendingWrite(r.Printer, w.Overwrite)
	return answer{data, text + "_plan", words}, nil
}

// folder builds the answer of a command that writes files into a folder.
func (r request) folder(p client.Parts, err error) (answer, error) {
	if err != nil {
		return answer{}, err
	}
	data := fields{"folder": p.Folder, "files": p.Names, "file_count": len(p.Names), "pages": p.Pages}
	for name, value := range p.Facts {
		data[name] = value
	}
	names := make([]string, 0, len(p.Names))
	for _, name := range p.Names {
		names = append(names, "\n  "+show(name))
	}
	words := fields{"Folder": show(p.Folder), "Files": len(p.Names), "Names": strings.Join(names, ""), "Size": r.Printer.Size(p.Bytes)}
	if !r.dry() {
		data["bytes_written"] = p.Bytes
		return answer{data, "folder", words}, nil
	}
	data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(r.Printer, false)
	return answer{data, "folder_plan", words}, nil
}

// items builds the answer of a list, with one line per item.
func (r request) items(count int, lines []string, data fields) answer {
	data["input"] = r.Args[0]
	text := ""
	for _, one := range lines {
		text += "\n  " + one
	}
	return answer{data, "items", fields{"Input": show(r.Args[0]), "Total": count, "Lines": text}}
}

func sorted(names []string) []string {
	slices.Sort(names)
	return names
}
