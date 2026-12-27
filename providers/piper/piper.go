// Package piper synthesizes speech with an existing local voice.
package piper

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/piper/client"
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
	"piper text": handle, "piper file": handle, "piper lines": handle,
}}

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.Request{Voice: call.Args[0], Input: call.Args[1], Output: call.Args[2], File: call.Path != "piper text", Lines: call.Path == "piper lines", Dry: call.Flags["dry-run"] == "true"}
	n, bad, err := client.Run(ctx, call, manifest, r)
	if bad != nil {
		return *bad
	}
	if err != nil {
		code, key := contract.Runtime, "runtime"
		switch {
		case errors.Is(err, client.ErrIdentity):
			code, key = contract.PrereqMissing, "identity"
		case errors.Is(err, client.ErrVoice):
			code, key = "PIPER_VOICE_UNAVAILABLE", "voice"
		case errors.Is(err, client.ErrInput):
			code, key = "PIPER_INVALID_TEXT", "input"
		case errors.Is(err, client.ErrOccupied):
			code, key = "PIPER_OUTPUT_CONFLICT", "occupied"
		}
		return provider.Fail(call, code, "piper.error."+key, "piper.hint."+key, nil)
	}
	result := map[string]any{"output": r.Output, "files": n}
	key := "piper.done"
	if r.Dry {
		result["dry_run"] = true
		result["pending_checks"] = provider.PendingWrite(call.Printer, false)
		key = "piper.plan"
	}
	provider.PrintLine(call, call.Printer.N(key, n, map[string]any{"Output": provider.Display(r.Output), "Count": n}))
	return contract.Outcome{Data: result}
}
