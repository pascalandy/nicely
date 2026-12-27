// Package ffmpeg provides bounded media operations through Nicely.
package ffmpeg

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/providers/ffmpeg/client"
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

// Provider registers the ffmpeg commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ffmpeg list formats":           handler(listFormats, false),
		"ffmpeg list codecs":            handler(listCodecs, false),
		"ffmpeg list filters":           handler(listFilters, false),
		"ffmpeg list pixel-formats":     handler(listPixelFormats, false),
		"ffmpeg list sample-formats":    handler(listSampleFormats, false),
		"ffmpeg list channel-layouts":   handler(listChannelLayouts, false),
		"ffmpeg list bitstream-filters": handler(listBitstreamFilters, false),
		"ffmpeg list protocols":         handler(listProtocols, false),
		"ffmpeg list dispositions":      handler(listDispositions, false),
		"ffmpeg list colors":            handler(listColors, false),
		"ffmpeg list hwaccels":          handler(listHWAccels, false),
		"ffmpeg list sources":           handler(listSources, false),
		"ffmpeg list sinks":             handler(listSinks, false),
		"ffmpeg inspect":                handler(inspectMedia, false),
		"ffmpeg verify":                 handler(verifyMedia, false),
		"ffmpeg convert":                handler(convertMedia, true),
		"ffmpeg remux":                  handler(remuxMedia, true),
		"ffmpeg trim":                   handler(trimMedia, true),
		"ffmpeg concat":                 handler(concatMedia, true),
		"ffmpeg mux":                    handler(muxMedia, true),
		"ffmpeg filter":                 handler(filterMedia, true),
		"ffmpeg audio extract":          handler(audioExtract, true),
		"ffmpeg audio convert":          handler(audioConvert, true),
		"ffmpeg audio strip":            handler(audioStrip, true),
		"ffmpeg video gif":              handler(videoGIF, true),
		"ffmpeg video frames":           handler(videoFrames, true),
		"ffmpeg video from-images":      handler(videoFromImages, true),
		"ffmpeg video scale":            handler(videoScale, true),
		"ffmpeg video two-pass":         handler(videoTwoPass, true),
		"ffmpeg subtitle add":           handler(subtitleAdd, true),
		"ffmpeg subtitle extract":       handler(subtitleExtract, true),
		"ffmpeg subtitle strip":         handler(subtitleStrip, true),
		"ffmpeg metadata read":          handler(metadataRead, false),
		"ffmpeg metadata set":           handler(metadataSet, true),
		"ffmpeg attachment add":         handler(attachmentAdd, true),
		"ffmpeg attachment extract":     handler(attachmentExtract, true),
		"ffmpeg attachment extract-all": handler(attachmentExtractAll, true),
		"ffmpeg generate":               handler(generateMedia, true),
		"ffmpeg capture":                handler(captureMedia, true),
		"ffmpeg sdp":                    handler(exportSDP, true),
	},
}

type fields = map[string]any

type report struct {
	data  fields
	lines []string
}

type (
	execution          func(context.Context, *client.Client) (report, error)
	prepare            func(*request) execution
	validatable        interface{ Validate() error }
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
			r.checkOutput()
			if r.err != nil {
				return r.failure(r.err)
			}
			files := []string{r.output}
			var dirs []string
			if r.framePat && client.IsPattern(r.output) {
				dirs = []string{client.PatternDir(r.output)}
				files = nil
			} else if r.outputDir {
				dirs = []string{r.output}
				files = nil
			}
			for _, extra := range r.extraOuts {
				files = append(files, extra.path)
			}
			var err error
			ctx, err = platform.PrepareOutputs(ctx, files, dirs...)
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
					return r.problem(code, key, "ffmpeg.confirm.hint", nil)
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
		return provider.PublicationWarnings(ctx, call, outcome)
	}
}

func writing[T validatable](r *request, method writeMethod[T], req T) execution {
	r.reject(req.Validate())
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := method(c, ctx, req)
		if err != nil {
			return report{}, err
		}
		return r.writeReport(result), nil
	}
}

func (r *request) writeReport(res client.WriteResult) report {
	data := fields{"output": res.Output}
	if len(res.Outputs) > 0 {
		data["outputs"] = res.Outputs
	}
	if res.SizeBytes > 0 {
		data["size_bytes"] = res.SizeBytes
	}
	if res.Progress != nil {
		data["progress"] = res.Progress
	}
	if res.Benchmark != nil {
		data["benchmark"] = res.Benchmark
	}
	if res.ReportFile != "" {
		data["report_file"] = res.ReportFile
	}
	return report{
		data:  data,
		lines: r.text("ffmpeg.text.wrote", fields{"Path": display(res.Output)}),
	}
}

func (r *request) confirmationNeeded() bool {
	return r.change != "" && !r.is("force")
}

func (r *request) confirm(ctx context.Context) (contract.Code, string) {
	if r.call.Mode != contract.Interactive {
		return contract.ConfirmationRequired, "ffmpeg.confirm.required"
	}
	p := r.call.Printer
	noColor := os.Getenv("NO_COLOR") != ""
	facts := []tui.Fact{{Label: p.T("ffmpeg.confirm.output"), Value: display(r.output)}}
	if r.conflict && r.change != "ffmpeg.confirm.overwrite" {
		facts = append(facts, tui.Fact{Label: p.T("ffmpeg.confirm.existing"), Value: p.T("ffmpeg.confirm.replace_outputs")})
	}
	yes, err := tui.Confirm(ctx, r.call.Stdin, r.call.Stdout, noColor, tui.Confirmation{
		Question: p.T(r.change),
		Facts:    facts,
		Choices:  p.T("ffmpeg.confirm.choices"),
		Yes:      p.T("ffmpeg.confirm.yes"),
	})
	switch {
	case err != nil:
		return contract.Runtime, "ffmpeg.error.runtime"
	case !yes:
		return contract.ConfirmationRequired, "ffmpeg.confirm.declined"
	default:
		r.confirmed = true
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

func (r *request) count(id string, n int) []string {
	if r.call.JSON {
		return nil
	}
	return []string{r.call.Printer.N(id, n)}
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
		return r.problem(client.CodeFileNotFound, "ffmpeg.error.file", "ffmpeg.hint.file", fields{"Path": display(path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		data := fields{"Field": usage.Name, "Command": r.call.Path}
		for name, value := range usage.HintData {
			data[name] = value
		}
		message, hint := "ffmpeg.error.usage", "ffmpeg.hint.usage"
		if usage.Name != "" {
			message = "ffmpeg.error.field"
		} else if usage.Reason != "" {
			data["Detail"] = i18n.Clip(usage.Reason)
			message = "ffmpeg.error.usage_detail"
		}
		if usage.HintKey != "" {
			hint = "ffmpeg.hint." + usage.HintKey
		}
		return r.problem(contract.UsageInvalid, message, hint, data)
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code := contract.Code(coded.Code())
		if id, found := errorCatalog[code]; found {
			return r.problem(code, "ffmpeg.error."+id, "ffmpeg.hint."+id, nil)
		}
	}
	return r.problem(contract.Runtime, "ffmpeg.error.runtime", "ffmpeg.hint.runtime", nil)
}

var errorCatalog = map[contract.Code]string{
	client.CodeInvalidMedia:       "invalid_media",
	client.CodeCodecNotFound:      "codec",
	client.CodeFormatNotFound:     "format",
	client.CodeFilterInvalid:      "filter",
	client.CodeStreamNotFound:     "stream",
	client.CodeMuxIncompatible:    "mux",
	client.CodeHWAccelUnavailable: "hwaccel",
	client.CodeErrorRateExceeded:  "error_rate",
	client.CodeDeviceUnsupported:  "device",
}
