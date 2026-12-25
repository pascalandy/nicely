package atool

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type packer func(context.Context, provider.Call, client.PackRequest) ([]client.Packed, error)

// pack runs the work, and asks for each existing output on its own.
func pack(ctx context.Context, call provider.Call, r client.PackRequest, do packer) ([]client.Packed, *contract.Outcome) {
	r.DryRun = on(call, "dry-run")
	for i := range r.Outputs {
		r.Outputs[i].Force = on(call, "force")
	}
	for {
		done, err := do(ctx, call, r)
		occupied, ok := errors.AsType[*client.OverwriteError](err)
		if err == nil {
			return done, nil
		}
		if !ok || r.DryRun {
			out := mapError(call, err)
			return nil, &out
		}
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return nil, &denied
		}
		for i := range r.Outputs {
			if r.Outputs[i].Path == occupied.Path {
				if r.Outputs[i].Force {
					out := mapError(call, err)
					return nil, &out
				}
				r.Outputs[i].Force = true
			}
		}
	}
}

// answer gives the data that a run and its dry run share.
func answer(call provider.Call, data fields, overwrites bool) bool {
	if !on(call, "dry-run") {
		data["overwritten"] = overwrites
		return false
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, overwrites, provider.PendingWrite(call.Printer, overwrites)
	return true
}

func handleCreate(ctx context.Context, call provider.Call) contract.Outcome {
	if len(call.Args) < 2 {
		return mapError(call, usage("input", "give the output and one input or more"))
	}
	r := client.PackRequest{Format: call.Flags["format"], Outputs: []client.Pack{{Path: call.Args[0], Inputs: call.Args[1:]}}}
	if raw, ok := call.Flags["level"]; ok {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return mapError(call, usage("level", "invalid --level value"))
		}
		r.Level = &n
	}
	done, refused := pack(ctx, call, r, newClient().Create)
	if refused != nil {
		return *refused
	}
	p := done[0]
	data := totals(fields{"output": p.Path, "format": p.Format, "bytes_written": p.Written, "smaller": p.Written < p.Bytes}, p.Totals)
	text := fields{"Output": provider.Display(p.Path), "Format": p.Format, "Size": call.Printer.Size(p.Written)}
	if answer(call, data, p.Overwrite) {
		return say(call, data, "atool.text.create_plan", p.Files, text)
	}
	return say(call, data, "atool.text.create_done", p.Files, text)
}

func handleRepack(ctx context.Context, call provider.Call) contract.Outcome {
	if len(call.Args) != 2 {
		return mapError(call, usage("input", "give the archive and the output"))
	}
	r := client.PackRequest{Outputs: []client.Pack{{Path: call.Args[1], Inputs: call.Args[:1]}}}
	done, refused := pack(ctx, call, r, newClient().Repack)
	if refused != nil {
		return *refused
	}
	p := done[0]
	data := totals(fields{
		"archive": call.Args[0], "output": p.Path, "from": p.From, "format": p.Format,
		"bytes_before": p.Before, "bytes_written": p.Written, "bytes_saved": p.Before - p.Written,
	}, p.Totals)
	text := fields{
		"Archive": provider.Display(call.Args[0]), "Output": provider.Display(p.Path),
		"Before": call.Printer.Size(p.Before), "Size": call.Printer.Size(p.Written),
	}
	if answer(call, data, p.Overwrite) {
		return say(call, data, "atool.text.repack_plan", p.Files, text)
	}
	return say(call, data, "atool.text.repack_done", p.Files, text)
}

func handleCreateEach(ctx context.Context, call provider.Call) contract.Outcome {
	return packEach(ctx, call, "create", newClient().Create, func(input string) string { return input })
}

func handleRepackEach(ctx context.Context, call provider.Call) contract.Outcome {
	return packEach(ctx, call, "repack", newClient().Repack, client.Stem)
}

// packEach gives each input an output of its own in one folder.
func packEach(ctx context.Context, call provider.Call, verb string, do packer, stem func(string) string) contract.Outcome {
	r := client.PackRequest{Format: call.Flags["format"]}
	if len(call.Args) == 0 || r.Format == "" {
		return mapError(call, usage("format", "give --format and one input or more"))
	}
	for _, input := range call.Args {
		name := filepath.Base(strings.TrimRight(input, "/"))
		if name == "." || name == ".." || name == "/" {
			return mapError(call, usage("name", "an input needs a name of its own"))
		}
		output := strings.TrimSuffix(into(call), "/") + "/" + stem(name) + "." + strings.TrimPrefix(r.Format, ".")
		r.Outputs = append(r.Outputs, client.Pack{Path: strings.TrimPrefix(output, "./"), Inputs: []string{input}})
	}
	done, refused := pack(ctx, call, r, do)
	if refused != nil {
		return *refused
	}
	var sum client.Totals
	outputs, before, written, overwrites := []string{}, int64(0), int64(0), false
	for _, p := range done {
		sum.Join(p.Totals)
		outputs = append(outputs, p.Path)
		before, written, overwrites = before+p.Before, written+p.Written, overwrites || p.Overwrite
		provider.PrintLine(call, call.Printer.T("atool.text.entry", fields{"Name": provider.Display(p.Path)}))
	}
	data := totals(fields{"outputs": outputs, "count": len(outputs), "format": done[0].Format, "bytes_before": before, "bytes_written": written}, sum)
	text := fields{"Size": call.Printer.Size(written)}
	if answer(call, data, overwrites) {
		return say(call, data, "atool.text."+verb+"_each_plan", len(outputs), text)
	}
	return say(call, data, "atool.text."+verb+"_each_done", len(outputs), text)
}
