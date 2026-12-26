// Package wireguard makes WireGuard keys through Nicely.
package wireguard

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/wireguard/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var wg = client.Client{Manifest: manifest}

// Provider registers the wireguard commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"wireguard genkey": saving("genkey", wg.Genkey),
		"wireguard genpsk": saving("genpsk", wg.Genpsk),
		"wireguard pubkey": saving("pubkey", wg.Pubkey),
	},
}

type fields = map[string]any

var fileMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidKey:       "invalid_key",
	client.CodeOutputExists:     "output_exists",
	client.CodeOutputNotPrivate: "output_not_private",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var file *client.FileError
	if errors.As(err, &file) {
		name := fileMessages[file.Code]
		return provider.Fail(call, file.Code, "wireguard.error."+name, "wireguard.hint."+name, fields{"Path": provider.Display(file.Path)})
	}
	var path *client.PathError
	if errors.As(err, &path) {
		name := "input"
		if path.Output {
			name = "output"
		}
		return provider.Fail(call, contract.UsageInvalid, "wireguard.error."+name, "wireguard.hint."+name, fields{"Path": provider.Display(path.Path)})
	}
	return provider.Fail(call, contract.Runtime, "wireguard.error.runtime", "wireguard.hint.runtime", nil)
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// saving answers with the path of the key, never with the key.
func saving(verb string, save func(context.Context, provider.Call, client.Request) (client.Result, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := client.Request{Output: argAt(call.Args, 0), DryRun: call.Flags["dry-run"] == "true"}
		if verb == "pubkey" {
			r.Input, r.Output = argAt(call.Args, 0), argAt(call.Args, 1)
		}
		res, err := save(ctx, call, r)
		if err != nil {
			return mapError(call, err)
		}
		data, text := fields{"output": r.Output}, "wireguard.text."+verb
		if verb == "pubkey" {
			data["input"], data["clamped"] = r.Input, res.Clamped
		}
		if r.DryRun {
			text = "wireguard.text.plan"
			data["dry_run"], data["overwrite"] = true, false
			data["pending_checks"] = append(provider.PendingWrite(call.Printer, false),
				provider.PendingCheck{ID: "output.private", Message: call.Printer.T("wireguard.pending.private")})
		} else {
			data["bytes_written"] = res.Bytes
		}
		provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(r.Output)}))
		if verb == "pubkey" && !res.Clamped {
			provider.PrintLine(call, call.Printer.T("wireguard.text.unclamped"))
		}
		return contract.Outcome{Data: data}
	}
}
