// Package subliminal provides bounded subtitle download and cache management through Nicely.
package subliminal

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/subliminal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the subliminal commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"subliminal cache clear": handleCacheClear,
		"subliminal download":    handleDownload,
	},
}

type fields = map[string]any

type pendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

func display(value string) string {
	return strconv.QuoteToGraphic(i18n.Clip(value))
}

func (r *request) print(line string) {
	if !r.call.JSON {
		_, _ = fmt.Fprintln(r.call.Stdout, line)
	}
}

func (r *request) problem(code contract.Code, message, hint string, data fields) contract.Problem {
	return contract.Problem{
		Code:    code,
		Message: r.call.Printer.T(message, data),
		Hint:    r.call.Printer.T(hint, data),
	}
}

func (r *request) fail(code contract.Code, message, hint string, data fields) contract.Outcome {
	return contract.Outcome{Errors: []contract.Problem{r.problem(code, message, hint, data)}}
}

func (r *request) confirm(ctx context.Context, questionKey string, facts []tui.Fact) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "subliminal.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T(questionKey),
		Facts:    facts,
		Choices:  p.T("subliminal.confirm.choices"),
		Yes:      p.T("subliminal.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "subliminal.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "subliminal.confirm.declined"
	default:
		return "", ""
	}
}

func (r *request) failure(err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var langErr *client.InvalidLanguageError
	if errors.As(err, &langErr) {
		detail := langErr.Language
		if detail == "" {
			detail = langErr.Outside
		}
		return r.fail(client.CodeInvalidLanguage, "subliminal.error.invalid_language", "subliminal.hint.invalid_language", fields{"Detail": display(detail)})
	}
	var encErr *client.InvalidEncodingError
	if errors.As(err, &encErr) {
		detail := encErr.Encoding
		if detail == "" {
			detail = encErr.Outside
		}
		return r.fail(client.CodeInvalidEncoding, "subliminal.error.invalid_encoding", "subliminal.hint.invalid_encoding", fields{"Detail": display(detail)})
	}
	var cfgErr *client.ConfigInvalidError
	if errors.As(err, &cfgErr) {
		if cfgErr.MsgKey != "" {
			data := fields{"Path": display(cfgErr.Path)}
			if cfgErr.Key != "" {
				data["Key"] = cfgErr.Key
			}
			if cfgErr.OutsideErr != nil {
				data["Detail"] = i18n.OutsideError(cfgErr.OutsideErr)
			}
			return r.fail(client.CodeConfigInvalid, "subliminal.error."+cfgErr.MsgKey, "subliminal.hint.config_invalid", data)
		}
		return r.fail(client.CodeConfigInvalid, "subliminal.error.config_invalid", "subliminal.hint.config_invalid", fields{"Detail": i18n.Clip(cfgErr.Outside)})
	}
	var dirErr *client.DirectoryNotFoundError
	if errors.As(err, &dirErr) {
		detail := dirErr.Path
		if detail == "" {
			detail = dirErr.Outside
		}
		return r.fail(client.CodeDirectoryNotFound, "subliminal.error.directory_not_found", "subliminal.hint.directory_not_found", fields{"Detail": display(detail)})
	}
	var provErr *client.ProviderFailedError
	if errors.As(err, &provErr) {
		return r.fail(client.CodeProviderFailed, "subliminal.error.provider_failed", "subliminal.hint.provider_failed", fields{
			"Providers": strings.Join(provErr.Providers, ", "),
		})
	}
	var vidErr *client.VideoError
	if errors.As(err, &vidErr) {
		return r.fail(client.CodeVideoError, "subliminal.error.video_error", "subliminal.hint.video_error", fields{"Path": display(vidErr.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for k, v := range usage.HintData {
			data[k] = v
		}
		message, hint := "subliminal.error.usage", "subliminal.hint.usage"
		if usage.Name != "" {
			message = "subliminal.error.field"
		} else if usage.Outside != "" {
			data["Detail"] = i18n.Clip(usage.Outside)
			message = "subliminal.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "subliminal.hint." + usage.HintKey
		}
		return r.fail(contract.UsageInvalid, message, hint, data)
	}
	var rtErr *client.RuntimeError
	if errors.As(err, &rtErr) {
		if rtErr.MsgKey != "" {
			data := fields{}
			if rtErr.ExitCode != 0 {
				data["Exit"] = rtErr.ExitCode
			}
			if rtErr.Outside != "" {
				data["Detail"] = i18n.Clip(rtErr.Outside)
			}
			return r.fail(contract.Runtime, "subliminal.error."+rtErr.MsgKey, "subliminal.hint.runtime", data)
		}
		if rtErr.Outside != "" {
			return r.fail(contract.Runtime, "subliminal.error.runtime_detail", "subliminal.hint.runtime", fields{"Detail": i18n.Clip(rtErr.Outside)})
		}
	}
	return r.fail(contract.Runtime, "subliminal.error.runtime", "subliminal.hint.runtime", nil)
}

func (r *request) configWarnings(raw []string) []contract.Problem {
	if len(raw) == 0 {
		return nil
	}
	out := make([]contract.Problem, 0, len(raw))
	for _, detail := range raw {
		out = append(out, r.problem(client.WarnConfigWarning, "subliminal.warning.config", "subliminal.warning.config_hint", fields{"Detail": i18n.Clip(detail)}))
	}
	return out
}
