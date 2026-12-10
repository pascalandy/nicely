// Package qpdf provides local PDF inspection and transformations.
package qpdf

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider declares the qpdf commands and their bundled metadata.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"qpdf pdf check":          report("check"),
	"qpdf pdf linearization":  report("check-linearization"),
	"qpdf pdf hints":          report("show-linearization"),
	"qpdf pdf count":          client.Pages,
	"qpdf pdf encryption":     report("show-encryption"),
	"qpdf pdf encrypted":      encrypted,
	"qpdf pdf password":       password,
	"qpdf pdf pages":          report("show-pages"),
	"qpdf pdf xref":           report("show-xref"),
	"qpdf pdf object":         report("show-object"),
	"qpdf attachment list":    report("list-attachments"),
	"qpdf pdf inspect":        client.Inspect,
	"qpdf attachment extract": client.Extract,
	"qpdf pdf write":          client.Write,
}}

func report(flag string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome { return client.Report(ctx, call, flag) }
}

func password(ctx context.Context, call provider.Call) contract.Outcome {
	return client.Password(ctx, call, false)
}

func encrypted(ctx context.Context, call provider.Call) contract.Outcome {
	return client.Password(ctx, call, true)
}
