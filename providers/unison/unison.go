// Package unison synchronizes two local folders.
package unison

import (
	"context"
	"embed"
	"os"

	"github.com/pascalandy/nicely/providers/unison/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider exposes three local synchronization operations.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"unison sync":   handleSync,
		"unison prefer": handlePrefer,
		"unison path":   handlePath,
	},
}

func argAt(args []string, index int) string {
	if index < len(args) {
		return args[index]
	}
	return ""
}

func handleSync(ctx context.Context, call provider.Call) contract.Outcome {
	left, right := argAt(call.Args, 0), argAt(call.Args, 1)
	plan, bad := client.PrepareSync(ctx, call, manifest, left, right)
	if bad != nil {
		return *bad
	}
	return finish(ctx, call, plan, left, right)
}

func handlePrefer(ctx context.Context, call provider.Call) contract.Outcome {
	left, right, side := argAt(call.Args, 0), argAt(call.Args, 1), argAt(call.Args, 2)
	plan, bad := client.PreparePrefer(ctx, call, manifest, left, right, side)
	if bad != nil {
		return *bad
	}
	return finish(ctx, call, plan, left, right)
}

func handlePath(ctx context.Context, call provider.Call) contract.Outcome {
	left, right, relative := argAt(call.Args, 0), argAt(call.Args, 1), argAt(call.Args, 2)
	plan, bad := client.PreparePath(ctx, call, manifest, left, right, relative)
	if bad != nil {
		return *bad
	}
	return finish(ctx, call, plan, left, right)
}

func finish(ctx context.Context, call provider.Call, plan client.Plan, left, right string) contract.Outcome {
	if call.Flags["dry-run"] == "true" {
		message := call.Printer.T("unison.plan")
		provider.PrintLine(call, message)
		return contract.Outcome{Data: map[string]any{
			"left": left, "right": right, "dry_run": true, "overwrite": true,
			"pending_checks": []provider.PendingCheck{{ID: "sync.transfer", Message: message}},
		}}
	}
	if call.Flags["force"] != "true" {
		if refusal := confirm(ctx, call, left, right); refusal != nil {
			return *refusal
		}
	}
	items, bad := plan.Run(ctx, call)
	if bad != nil {
		return *bad
	}
	provider.PrintLine(call, call.Printer.T("unison.done", map[string]any{"Count": len(items)}))
	for _, s := range items {
		provider.PrintLine(call, call.Printer.T("unison.item", map[string]any{"Item": provider.Display(s)}))
	}
	return contract.Outcome{Data: map[string]any{"skipped": len(items), "items": items}}
}

func confirm(ctx context.Context, call provider.Call, left, right string) *contract.Outcome {
	p := call.Printer
	if call.Mode == contract.Interactive {
		yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
			Question: p.T("unison.ask"),
			Facts:    []tui.Fact{{Label: p.T("unison.left"), Value: provider.Display(left)}, {Label: p.T("unison.right"), Value: provider.Display(right)}},
			Choices:  p.T("confirm.choices"), Yes: p.T("confirm.yes"),
		})
		if err != nil {
			out := provider.Fail(call, contract.Runtime, "unison.prompt-error", "unison.inspect", nil)
			return &out
		}
		if yes {
			return nil
		}
	}
	out := provider.Fail(call, contract.ConfirmationRequired, "unison.consent", "unison.authorize", map[string]any{"Left": provider.Display(left), "Right": provider.Display(right)})
	return &out
}
