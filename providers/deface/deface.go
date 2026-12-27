// Package deface masks detected faces in local media.
package deface

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/deface/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the local face filter.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{"deface mask": mask}}

func mask(ctx context.Context, c provider.Call) contract.Outcome {
	on := func(k string) bool { return c.Flags[k] == "true" }
	r := client.Request{Input: c.Args[0], Output: c.Args[1], Style: c.Flags["style"], Threshold: c.Flags["threshold"], Replacement: c.Flags["replacement"], Boxes: on("boxes"), Scores: on("scores"), Audio: on("keep-audio"), Metadata: on("keep-metadata"), Dry: on("dry-run")}
	if r.Style == "" {
		r.Style = "blur"
	}
	res, f := client.Mask(ctx, c, manifest, r)
	if f != nil {
		if f.Problem != nil {
			return *f.Problem
		}
		msg, hint := "runtime", "retry"
		switch f.Code {
		case "DEFACE_INPUT":
			msg, hint = "invalid", "fix"
		case "DEFACE_OUTPUT":
			msg, hint = "destination", "choose"
		case "DEFACE_EXISTS":
			msg, hint = "exists", "unused"
		}
		return provider.Fail(c, f.Code, "deface."+msg, "deface."+hint, nil)
	}
	data := map[string]any{"input": r.Input, "output": r.Output, "style": r.Style}
	key := "deface.done"
	if r.Dry {
		key = "deface.plan"
		data["dry_run"], data["overwrite"] = true, false
		data["pending_checks"] = append(provider.PendingWrite(c.Printer, false), provider.PendingCheck{ID: "deface.mask", Message: c.Printer.T("deface.pending")})
	} else {
		data["bytes_written"], data["frames"], data["changed_pixels"] = res.Bytes, res.Frames, res.Changed
		data["audio"], data["metadata"] = res.Audio, res.Metadata
	}
	provider.PrintLine(c, c.Printer.T(key, map[string]any{"Output": provider.Display(r.Output)}))
	return contract.Outcome{Data: data}
}
