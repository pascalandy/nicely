// Package yq provides bounded local YAML and configuration file commands through yq.
package yq

import (
	"context"
	"embed"
	"encoding/json"
	"errors"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the yq commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"yq query":                  values(client.Client.Query),
		"yq front-matter query":     values(client.Client.FrontMatterQuery),
		"yq check":                  check,
		"yq inspect":                inspect,
		"yq transform":              write(client.Client.Transform, oneInput),
		"yq text":                   write(client.Client.Text, oneInput),
		"yq front-matter transform": write(client.Client.FrontMatterTransform, oneInput),
		"yq build":                  write(client.Client.Build, noInput),
		"yq edit":                   write(client.Client.Edit, inPlace),
		"yq combine":                write(client.Client.Combine, manyInputs),
		"yq split":                  split,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

// request reads the flags that the commands share. A command declares only the flags that it takes.
func request(call provider.Call) client.Request {
	on := func(name string) bool { return call.Flags[name] == "true" }
	return client.Request{
		Expression: call.Args[0], From: call.Flags["from"], To: call.Flags["to"],
		NUL: on("nul"), Name: call.Flags["name"], Force: on("force"), DryRun: on("dry-run"),
		Allowed: map[string]bool{},
		Options: client.Options{
			Indent: call.Flags["indent"], Pretty: on("pretty"), CompactSequence: on("compact-sequence"),
			CSVSeparator:       call.Flags["csv-separator"],
			XMLAttributePrefix: call.Flags["xml-attribute-prefix"], XMLContentName: call.Flags["xml-content-name"],
			XMLSkipDirectives: on("xml-skip-directives"), XMLSkipProcInst: on("xml-skip-instructions"),
			PropertiesSeparator: call.Flags["properties-separator"], PropertiesBrackets: on("properties-brackets"),
			LuaUnquoted: on("lua-unquoted"), LuaGlobals: on("lua-globals"),
			INIKeepQuotes: on("ini-keep-quotes"), ShellSeparator: call.Flags["shell-separator"],
		},
	}
}

func reading(call provider.Call) client.Request {
	req := request(call)
	req.Inputs = call.Args[1:]
	return req
}

func values(run func(client.Client, context.Context, provider.Call, client.Request) ([]json.RawMessage, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		found, err := run(newClient(), ctx, call, reading(call))
		if err != nil {
			return fail(call, err)
		}
		for _, v := range found {
			provider.PrintLine(call, client.Line(v))
		}
		if len(found) == 0 {
			provider.PrintLine(call, call.Printer.T("yq.text.no_value"))
		}
		return contract.Outcome{Data: fields{"values": found, "count": len(found)}}
	}
}

func check(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Check(ctx, call, reading(call))
	if err != nil {
		return fail(call, err)
	}
	text := "yq.text.check_false"
	if res.Passed {
		text = "yq.text.check_true"
	}
	provider.PrintLine(call, call.Printer.T(text))
	return contract.Outcome{Data: fields{"passed": res.Passed, "count": res.Count}}
}

func inspect(ctx context.Context, call provider.Call) contract.Outcome {
	nodes, err := newClient().Inspect(ctx, call, reading(call))
	if err != nil {
		return fail(call, err)
	}
	size := 0
	for _, node := range nodes {
		size += node.Size()
		provider.PrintLine(call, call.Printer.T("yq.text.node", fields{
			"Kind": node.Kind, "Tag": provider.Display(node.Tag), "Line": node.Line, "Column": node.Column,
		}))
	}
	if len(nodes) == 0 {
		provider.PrintLine(call, call.Printer.T("yq.text.no_value"))
	}
	return contract.Outcome{Data: fields{"nodes": nodes, "count": len(nodes), "node_count": size}}
}

// layout reads the paths of a writing command from its arguments, and names the inputs in the answer.
type layout func(args []string, req *client.Request, data fields)

func oneInput(args []string, req *client.Request, data fields) {
	req.Inputs, req.Output = args[1:2], args[2]
	data["input"] = args[1]
}

func noInput(args []string, req *client.Request, _ fields) { req.Output = args[1] }

func inPlace(args []string, req *client.Request, _ fields) {
	req.Inputs, req.Output = args[1:2], args[1]
}

func manyInputs(args []string, req *client.Request, data fields) {
	req.Output, req.Inputs = args[1], args[2:]
	data["inputs"] = args[2:]
}

// confirmed repeats a refused run after a human agrees to replace each occupied path.
func confirmed(ctx context.Context, call provider.Call, req *client.Request, run func() error) (contract.Outcome, bool) {
	for {
		err := run()
		if err == nil {
			return contract.Outcome{}, true
		}
		var occupied *client.OverwriteRequiredError
		if !errors.As(err, &occupied) || req.DryRun || req.Allowed[occupied.Path] {
			return fail(call, err), false
		}
		if agreed, refused := provider.ConfirmOverwrite(ctx, call, occupied.Path); !agreed {
			return refused, false
		}
		req.Allowed[occupied.Path] = true
	}
}

func write(run func(client.Client, context.Context, provider.Call, client.Request) (client.WriteResult, error), paths layout) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		req, data := request(call), fields{}
		paths(call.Args, &req, data)
		data["output"] = req.Output
		var res client.WriteResult
		refused, ok := confirmed(ctx, call, &req, func() (err error) {
			res, err = run(newClient(), ctx, call, req)
			return err
		})
		if !ok {
			return refused
		}
		data["count"], data["complete"] = res.Count, res.Complete
		if call.Path == "yq edit" {
			data["changed"] = res.Changed
		}
		shown := fields{"Output": provider.Display(req.Output), "Size": call.Printer.Size(res.Bytes)}
		if req.DryRun {
			provider.PrintLine(call, call.Printer.T("yq.text.write_dry_run", shown))
			data["dry_run"], data["overwrite"] = true, res.Overwrite
			data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		} else {
			provider.PrintLine(call, call.Printer.T("yq.text.write_done", shown))
			data["bytes_written"] = res.Bytes
		}
		if !res.Complete {
			provider.PrintLine(call, call.Printer.T("yq.text.incomplete", shown))
		}
		return contract.Outcome{Data: data}
	}
}

func split(ctx context.Context, call provider.Call) contract.Outcome {
	req := request(call)
	req.Inputs, req.Output = call.Args[1:2], call.Args[2]
	var files []client.SplitFile
	refused, ok := confirmed(ctx, call, &req, func() (err error) {
		files, err = newClient().Split(ctx, call, req)
		if len(files) > 0 && err != nil {
			// Files already reached their paths, so the call never starts again.
			req.DryRun = true
		}
		return err
	})
	outputs, complete, overwrite := []fields{}, true, false
	for _, file := range files {
		item := fields{"path": file.Path}
		if !ok || !req.DryRun {
			item["bytes_written"] = file.Bytes
		}
		outputs = append(outputs, item)
		complete, overwrite = complete && file.Complete, overwrite || file.Replaces
	}
	if !ok {
		if len(files) > 0 {
			refused.Data = fields{"outputs": outputs}
		}
		return refused
	}
	data := fields{"input": req.Inputs[0], "folder": req.Output, "outputs": outputs, "count": len(files), "complete": complete}
	text := "yq.text.split_done"
	if req.DryRun {
		text = "yq.text.split_dry_run"
		data["dry_run"], data["overwrite"] = true, overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, overwrite)
	}
	shown := fields{"Output": provider.Display(req.Output), "Count": len(files)}
	provider.PrintLine(call, call.Printer.T(text, shown))
	if !complete {
		provider.PrintLine(call, call.Printer.T("yq.text.incomplete", shown))
	}
	return contract.Outcome{Data: data}
}
