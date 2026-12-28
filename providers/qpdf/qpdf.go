// Package qpdf provides bounded PDF operations through Nicely.
package qpdf

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the qpdf commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"qpdf check":                     handler(checkPDF, false),
		"qpdf inspect encrypted":         handler(inspectEncrypted, false),
		"qpdf inspect password":          handler(inspectPassword, false),
		"qpdf inspect encryption":        handler(inspectEncryption, false),
		"qpdf inspect linearization":     handler(inspectLinearization, false),
		"qpdf inspect page-count":        handler(inspectPageCount, false),
		"qpdf inspect pages":             handler(inspectPages, false),
		"qpdf inspect object":            handler(inspectObject, false),
		"qpdf inspect xref":              handler(inspectXref, false),
		"qpdf json export":               handler(exportJSON, false),
		"qpdf json write":                handler(writeJSON, true),
		"qpdf json create":               handler(createJSON, true),
		"qpdf json update":               handler(updateJSON, true),
		"qpdf page select":               handler(selectPages, true),
		"qpdf page split":                handler(splitPages, true),
		"qpdf page rotate":               handler(rotatePages, true),
		"qpdf page overlay":              handler(stampPages((*client.Client).PageOverlay), true),
		"qpdf page underlay":             handler(stampPages((*client.Client).PageUnderlay), true),
		"qpdf page set-labels":           handler(setLabels, true),
		"qpdf page remove-labels":        handler(simpleWrite((*client.Client).RemovePageLabels, "qpdf.confirm.labels"), true),
		"qpdf encrypt":                   handler(encryptPDF, true),
		"qpdf decrypt":                   handler(simpleWrite((*client.Client).Decrypt, ""), true),
		"qpdf remove-restrictions":       handler(simpleWrite((*client.Client).RemoveRestrictions, "qpdf.confirm.restrictions"), true),
		"qpdf copy-encryption":           handler(copyEncryption, true),
		"qpdf linearize":                 handler(linearizePDF, true),
		"qpdf attachment list":           handler(listAttachments, false),
		"qpdf attachment export":         handler(exportAttachment, true),
		"qpdf attachment add":            handler(addAttachment, true),
		"qpdf attachment copy":           handler(copyAttachments, true),
		"qpdf attachment remove":         handler(removeAttachment, true),
		"qpdf form flatten-annotations":  handler(flattenAnnotations, true),
		"qpdf form generate-appearances": handler(simpleWrite((*client.Client).GenerateAppearances, ""), true),
		"qpdf form remove":               handler(simpleWrite((*client.Client).RemoveAcroform, "qpdf.confirm.form"), true),
		"qpdf metadata remove":           handler(removeMetadata, true),
		"qpdf rewrite":                   handler(rewritePDF, true),
		"qpdf optimize-images":           handler(optimizeImages, true),
	},
}

type fields = map[string]any

type report struct {
	data     fields
	lines    []string
	warnings []string
}

type (
	execution          func(context.Context, *client.Client) (report, error)
	prepare            func(*request) execution
	writeMethod[T any] func(*client.Client, context.Context, T) (client.WriteResult, error)
)

func handler(plan prepare, writes bool) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r := newRequest(call, writes)
		run := plan(r)
		r.checkFiles()
		if r.err != nil {
			return r.failure(r.err)
		}
		c := client.New(call, manifest)
		if writes {
			var err error
			files := []string{r.output, r.pass1}
			if r.replaceInput {
				resolved, resolveErr := filepath.EvalSymlinks(r.input)
				if resolveErr != nil {
					return r.failure(resolveErr)
				}
				files = append(files, resolved+".~qpdf-orig")
			}
			var dirs []string
			if r.split {
				dirs = append(dirs, outputDir(r.output))
			}
			if r.streams != "" {
				dirs = append(dirs, outputDir(r.streams))
			}
			ctx, err = platform.PrepareOutputs(ctx, files, dirs...)
			r.checkOutput()
			if r.err != nil {
				return r.failure(r.err)
			}
			if err != nil {
				return r.failure(err)
			}
			if err := c.CheckProgram(ctx); err != nil {
				return r.failure(err)
			}
			if r.is("dry-run") {
				return r.dryRun()
			}
			if r.confirmationNeeded() {
				if code, key := r.confirm(ctx); code != "" {
					return r.problem(code, key, "qpdf.confirm.hint", nil)
				}
			}
		}
		result, err := run(ctx, c)
		if err != nil {
			return r.failure(err)
		}
		for _, line := range result.lines {
			r.print(line)
		}
		outcome := contract.Outcome{Data: result.data}
		if writes {
			outcome.Effect = contract.NonRepeatableEffect
		}
		if len(result.warnings) != 0 {
			outcome.Warnings = []contract.Problem{r.warning(result.warnings)}
		}
		return provider.PublicationWarnings(ctx, call, outcome)
	}
}

func writing[T any](r *request, method writeMethod[T], req T) execution {
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := method(c, ctx, req)
		return r.writeReport(result), err
	}
}

func (r *request) writeOutcome(result report, progress []string) report {
	if len(progress) > 0 {
		result.data["progress"] = progress
		if !r.call.JSON {
			result.lines = append(result.lines, progress...)
		}
	}
	return result
}

func simpleWrite(method writeMethod[client.SimpleWriteReq], change string) prepare {
	return func(r *request) execution {
		r.change = change
		return writing(r, method, client.SimpleWriteReq{Input: r.input, Output: r.output, Common: r.common})
	}
}

func (r *request) confirmationNeeded() bool {
	return r.change != "" && !r.is("force")
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "qpdf.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	facts := []tui.Fact{{Label: p.T("qpdf.confirm.output"), Value: display(r.output)}}
	if r.pass1 != "" {
		facts = append(facts, tui.Fact{Label: p.T("qpdf.confirm.pass1_output"), Value: display(r.pass1)})
	}
	if r.conflict && r.change != "qpdf.confirm.overwrite" {
		facts = append(facts, tui.Fact{Label: p.T("qpdf.confirm.existing"), Value: p.T("qpdf.confirm.replace_outputs")})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T(r.change),
		Facts:    facts,
		Choices:  p.T("qpdf.confirm.choices"),
		Yes:      p.T("qpdf.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "qpdf.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "qpdf.confirm.declined"
	default:
		return "", ""
	}
}

func (r *request) print(line string) {
	if !r.call.JSON {
		_, _ = fmt.Fprintln(r.call.Stdout, line)
	}
}

func (r *request) text(id string, data fields) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.T(id, data)}
}

func (r *request) count(id string, count int) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.N(id, count)}
}

func display(value string) string {
	return strconv.QuoteToGraphic(i18n.Clip(value))
}

func (r *request) problem(code contract.Code, message, hint string, data fields) contract.Outcome {
	return contract.Outcome{Errors: []contract.Problem{{
		Code: code, Message: r.call.Printer.T(message, data), Hint: r.call.Printer.T(hint, data),
	}}}
}

func (r *request) failure(err error) contract.Outcome {
	if out, ok := provider.PublicationFailure(r.call, err); ok {
		return out
	}
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var missing *client.FileNotFoundError
	if errors.As(err, &missing) {
		path := r.input
		if missing.Path != "" {
			path = missing.Path
		}
		return r.problem(client.CodeFileNotFound, "qpdf.error.file", "qpdf.hint.file", fields{"Path": display(path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for name, value := range usage.HintData {
			data[name] = value
		}
		message, hint := "qpdf.error.usage", "qpdf.hint.usage"
		if usage.Name != "" {
			message = "qpdf.error.field"
		} else if usage.Reason != "" {
			data["Detail"] = i18n.Clip(usage.Reason)
			message = "qpdf.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "qpdf.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, message, hint, data)
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code := contract.Code(coded.Code())
		if code == client.CodeInvalidJSON && r.call.Path == "qpdf json export" {
			return r.problem(code, "qpdf.error.json_schema", "qpdf.hint.json_schema", nil)
		}
		if id, found := errorCatalog[code]; found {
			return r.problem(code, "qpdf.error."+id, "qpdf.hint."+id, nil)
		}
	}
	return r.problem(contract.Runtime, "qpdf.error.runtime", "qpdf.hint.runtime", nil)
}

var errorCatalog = map[contract.Code]string{
	client.CodeInvalidPassword:    "password",
	client.CodeInvalidPDF:         "pdf",
	client.CodeAttachmentNotFound: "attachment",
	client.CodeInvalidJSON:        "json",
	client.CodeWeakCryptoRefused:  "weak_crypto",
	client.CodeCheckFailed:        "check",
}
