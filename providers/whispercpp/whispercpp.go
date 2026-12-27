// Package whispercpp transcribes local recordings with an existing model.
package whispercpp

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/whispercpp/client"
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
	"whispercpp text": handle, "whispercpp srt": handle, "whispercpp vtt": handle, "whispercpp lrc": handle,
	"whispercpp json": handle, "whispercpp csv": handle, "whispercpp translate": handle, "whispercpp detect": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	req := client.Request{Job: strings.TrimPrefix(c.Path, "whispercpp "), Audio: c.Args[0], Model: c.Args[1], Dry: c.Flags["dry-run"] == "true", Manifest: manifest}
	if req.Job != "detect" {
		req.Output = c.Args[2]
	}
	res, err := req.Run(ctx, c)
	switch {
	case res.Problem != nil:
		return *res.Problem
	case errors.Is(err, client.ErrInput):
		return provider.Fail(c, "WHISPERCPP_INPUT_INVALID", "whispercpp.invalid", "whispercpp.inputhint", nil)
	case errors.Is(err, client.ErrOccupied):
		return provider.Fail(c, "WHISPERCPP_OUTPUT_EXISTS", "whispercpp.occupied", "whispercpp.newpath", nil)
	case errors.Is(err, client.ErrPath):
		return provider.Fail(c, contract.UsageInvalid, "whispercpp.path", "whispercpp.newpath", nil)
	case err != nil:
		return provider.Fail(c, contract.Runtime, "whispercpp.runtime", "whispercpp.retry", nil)
	case req.Job == "detect":
		provider.PrintLine(c, c.Printer.T("whispercpp.language", fields{"Language": res.Language}))
		return contract.Outcome{Data: fields{"language": res.Language, "detected": true}}
	case req.Dry:
		pending := append(provider.PendingWrite(c.Printer, false), provider.PendingCheck{ID: "speech.decode", Message: c.Printer.T("whispercpp.pending")})
		provider.PrintLine(c, c.Printer.T("whispercpp.planned", fields{"Path": provider.Display(req.Output)}))
		return contract.Outcome{Data: fields{"dry_run": true, "output": req.Output, "pending_checks": pending}}
	default:
		provider.PrintLine(c, c.Printer.T("whispercpp.saved", fields{"Path": provider.Display(req.Output)}))
		return contract.Outcome{Data: fields{"output": req.Output, "bytes_written": res.Size, "segments": res.Segments}}
	}
}
