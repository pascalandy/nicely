// Package veracrypt creates encrypted file volumes and keyfiles, and tests VeraCrypt, through Nicely.
package veracrypt

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/veracrypt/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the veracrypt commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"veracrypt keyfile create": createKeyfile,
		"veracrypt test":           selfTest,
		"veracrypt volume create":  createVolume,
	},
}

type fields = map[string]any

var vera = client.Client{Manifest: manifest}

var messages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidPassword:  "invalid_password",
	client.CodeOutputExists:     "output_exists",
	client.CodeNoSpace:          "no_space",
	client.CodeSelfTestFailed:   "self_test_failed",
}

func mapError(call provider.Call, err error) contract.Outcome {
	if e, ok := errors.AsType[*client.OutcomeError](err); ok {
		return e.Outcome
	}
	if e, ok := errors.AsType[*client.VersionError](err); ok {
		return provider.Fail(call, contract.PrereqMissing, "veracrypt.error.version", "veracrypt.hint.version", fields{
			"Found": provider.Display(e.Found), "Version": client.MinVersion,
		})
	}
	if e, ok := errors.AsType[*client.CodeError](err); ok {
		name := messages[e.Code]
		return provider.Fail(call, e.Code, "veracrypt.error."+name, "veracrypt.hint."+name, fields{"Path": provider.Display(e.Path)})
	}
	if e, ok := errors.AsType[*client.UsageError](err); ok {
		return provider.Fail(call, contract.UsageInvalid, "veracrypt.error.usage", "veracrypt.hint."+e.Field, fields{"Detail": e.Detail})
	}
	return provider.Fail(call, contract.Runtime, "veracrypt.error.runtime", "veracrypt.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func argument(call provider.Call) string {
	if len(call.Args) == 0 {
		return ""
	}
	return call.Args[0]
}

func option(call provider.Call, name, fallback string) string {
	if value, given := call.Flags[name]; given {
		return value
	}
	return fallback
}

// answer gives the plan of a dry run, or the result. Text names the message of the result, and its plan has the ending _plan.
func answer(call provider.Call, text string, size int64, data fields) contract.Outcome {
	if call.Flags["dry-run"] == "true" {
		text += "_plan"
		data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(call.Printer, false)
	}
	data["output"], data["bytes"] = argument(call), size
	provider.PrintLine(call, call.Printer.T("veracrypt.text."+text, fields{"Path": provider.Display(argument(call)), "Size": call.Printer.Size(size)}))
	return contract.Outcome{Data: data}
}

func createVolume(ctx context.Context, call provider.Call) contract.Outcome {
	v := client.Volume{
		Path: argument(call), PasswordFile: call.Flags["password-file"], Size: call.Flags["size"],
		Encryption: option(call, "encryption", "aes"), Hash: option(call, "hash", "sha-512"), DryRun: call.Flags["dry-run"] == "true",
	}
	size, err := vera.CreateVolume(ctx, call, v)
	if err != nil {
		return mapError(call, err)
	}
	return answer(call, "volume", size, fields{"encryption": v.Encryption, "hash": v.Hash})
}

func createKeyfile(ctx context.Context, call provider.Call) contract.Outcome {
	size, err := vera.CreateKeyfile(ctx, call, argument(call), call.Flags["dry-run"] == "true")
	if err != nil {
		return mapError(call, err)
	}
	return answer(call, "keyfile", size, fields{})
}

func selfTest(ctx context.Context, call provider.Call) contract.Outcome {
	if err := vera.Test(ctx, call); err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("veracrypt.text.test", nil))
	return contract.Outcome{Data: fields{"passed": true}}
}
