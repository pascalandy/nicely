// Package marpcli converts a Markdown presentation to local files.
package marpcli

import (
	"context"
	"embed"
	"errors"
	"os"

	"github.com/pascalandy/nicely/providers/marpcli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"marpcli html": write, "marpcli pdf": write, "marpcli annotated": write, "marpcli pptx": write,
	"marpcli image": write, "marpcli images": write, "marpcli theme": write, "marpcli notes": write,
}}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	dry := call.Flags["dry-run"] == "true"
	res, err := client.Write(ctx, call, manifest, call.Flags["force"] == "true")
	if errors.Is(err, os.ErrExist) && !dry {
		ok, refusal := provider.ConfirmOverwrite(ctx, call, call.Args[1])
		if !ok {
			return refusal
		}
		res, err = client.Write(ctx, call, manifest, true)
	}
	if res.Problem != nil {
		return *res.Problem
	}
	if errors.Is(err, client.ErrNoNotes) {
		return provider.Fail(call, contract.UsageInvalid, "marpcli.empty", "marpcli.addnotes", nil)
	}
	if errors.Is(err, client.ErrInvalid) {
		return provider.Fail(call, contract.UsageInvalid, "marpcli.invalid", "marpcli.hint", nil)
	}
	if errors.Is(err, os.ErrExist) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(call.Args[1])})
	}
	if err != nil {
		return provider.Fail(call, contract.Runtime, "marpcli.runtime", "marpcli.retry", nil)
	}
	data := map[string]any{"output": call.Args[1]}
	msg := "marpcli.done"
	if dry {
		msg = "marpcli.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(call.Printer, res.Overwrite)
	} else {
		data["bytes_written"], data["files"] = res.Bytes, res.Files
	}
	provider.PrintLine(call, call.Printer.T(msg, map[string]any{"Output": provider.Display(call.Args[1])}))
	return contract.Outcome{Data: data}
}
