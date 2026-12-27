// Package unar exposes archive extraction and encoding discovery.
package unar

import (
	"context"
	"embed"
	"encoding/base64"
	"strings"

	"github.com/pascalandy/nicely/providers/unar/client"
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
	"unar extract": run, "unar read": run, "unar encodings": run,
}}

func run(ctx context.Context, c provider.Call) contract.Outcome {
	r, bad := client.Run(ctx, c, manifest)
	if bad != nil {
		return *bad
	}
	data := map[string]any{}
	switch c.Path {
	case "unar read":
		if !c.JSON && c.Stdout != nil {
			if _, err := c.Stdout.Write(r.Bytes); err != nil {
				return provider.Fail(c, contract.Runtime, "unar.failed", "unar.hint", nil)
			}
		}
		data["bytes"] = len(r.Bytes)
		data["base64"] = base64.StdEncoding.EncodeToString(r.Bytes)
	case "unar encodings":
		provider.PrintLine(c, strings.Join(r.Names, "\n"))
		data["names"] = r.Names
		data["count"] = len(r.Names)
	default:
		key := "unar.done"
		data["files"] = r.Files
		if c.Flags["dry-run"] == "true" {
			key = "unar.plan"
			data["dry_run"] = true
			data["pending_checks"] = provider.PendingWrite(c.Printer, c.Flags["overwrite"] == "true")
		}
		provider.PrintLine(c, c.Printer.T(key, map[string]any{"Count": r.Files}))
	}
	return contract.Outcome{Data: data}
}
