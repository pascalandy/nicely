// Package qalculate calculates, converts, and looks up units through Nicely.
package qalculate

import (
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/qalculate/client"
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

// Provider registers the qalculate commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"qalculate calculate": handleCalculate,
		"qalculate latex":     handleLatex,
		"qalculate bases":     handleBases,
		"qalculate run":       handleRun,
		"qalculate search":    listing(client.Everything),
		"qalculate functions": listing(client.Functions),
		"qalculate units":     listing(client.Units),
		"qalculate variables": listing(client.Variables),
		"qalculate prefixes":  listing(client.Prefixes),
		"qalculate info":      handleInfo,
	},
}

type fields = map[string]any

var qalc = client.Client{Manifest: manifest}

var subjectMessages = map[contract.Code]string{
	client.CodeInvalidExpression: "invalid_expression",
	client.CodeFunctionRefused:   "function_refused",
	client.CodeCommandRefused:    "command_refused",
	client.CodeNotANumber:        "not_a_number",
	client.CodeNameNotFound:      "name_not_found",
	client.CodeFileNotFound:      "file_not_found",
	client.CodePermissionDenied:  "permission_denied",
	client.CodeInvalidText:       "invalid_text",
	client.CodeTimeLimit:         "time_limit",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var subject *client.SubjectError
	if errors.As(err, &subject) {
		if name, ok := subjectMessages[subject.Code]; ok {
			message := "qalculate.error." + name
			if subject.Line > 0 {
				message += "_line"
			}
			return provider.Fail(call, subject.Code, message, "qalculate.hint."+name,
				fields{"Subject": provider.Display(subject.Subject), "Detail": i18n.Clip(subject.Detail), "Line": subject.Line})
		}
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "qalculate.error.usage", "qalculate.hint."+usage.Field, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "qalculate.error.runtime", "qalculate.hint.runtime", nil)
}

func options(call provider.Call) client.Options {
	return client.Options{
		Base:          call.Flags["base"],
		InputBase:     call.Flags["input-base"],
		Precision:     call.Flags["precision"],
		Approximation: call.Flags["approximation"],
		Angle:         call.Flags["angle"],
		TimeLimit:     call.Flags["time-limit"],
	}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
