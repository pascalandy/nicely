// Package dateutils adds durations to dates and times through Nicely.
package dateutils

import (
	"context"
	"embed"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the dateutils commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"dateutils add":           handleAdd,
		"dateutils add-durations": handleAddDurations,
		"dateutils add-list":      handleAddList,
		"dateutils add-text":      handleAddText,
	},
}

type fields = map[string]any

var dateadd = client.Client{Manifest: manifest}

var subjectMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidText:      "invalid_text",
	client.CodeInvalidDate:      "invalid_date",
	client.CodeInvalidDuration:  "invalid_duration",
	client.CodePartMissing:      "part_missing",
	client.CodeOutOfRange:       "out_of_range",
	client.CodeUnknownZone:      "unknown_zone",
	client.CodeUnknownLocale:    "unknown_locale",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.OutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var subject *client.SubjectError
	if errors.As(err, &subject) {
		if name, ok := subjectMessages[subject.Code]; ok {
			message := "dateutils.error." + name
			if subject.Line > 0 {
				message += "_line"
			}
			return provider.Fail(call, subject.Code, message, "dateutils.hint."+name, fields{"Subject": provider.Display(subject.Subject), "Line": subject.Line})
		}
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "dateutils.error.usage", "dateutils.hint."+usage.Field, fields{"Detail": usage.Detail})
	}
	return provider.Fail(call, contract.Runtime, "dateutils.error.runtime", "dateutils.hint.runtime", nil)
}

// options reads the flags. An empty value is a mistake of the caller, such as an unset variable, and never the default.
func options(call provider.Call) (client.Options, error) {
	for _, name := range []string{"format", "base", "locale", "from-locale", "from-zone", "zone"} {
		if value, given := call.Flags[name]; given && value == "" {
			return client.Options{}, &client.UsageError{Field: "empty", Detail: "--" + name}
		}
	}
	formats := call.Lists["input-format"]
	if slices.Contains(formats, "") {
		return client.Options{}, &client.UsageError{Field: "empty", Detail: "--input-format"}
	}
	return client.Options{
		Format: call.Flags["format"], Base: call.Flags["base"], Locale: call.Flags["locale"], FromLocale: call.Flags["from-locale"],
		FromZone: call.Flags["from-zone"], Zone: call.Flags["zone"], InputFormats: formats,
	}, nil
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// rest joins the words of a duration, so 1mo 2d and "1mo 2d" are one call.
func rest(args []string, from int) string {
	return strings.Join(args[min(from, len(args)):], " ")
}

var plainNumber = regexp.MustCompile(`^-?[0-9]{1,15}(?:\.[0-9]{1,9})?$`)

// measure adds the length of a result, and its number when the result is a plain number, such as %s or jdn.
func measure(data fields, prefix, result string) {
	data[prefix+"length"] = utf8.RuneCountInString(result)
	if text := strings.TrimSpace(result); plainNumber.MatchString(text) {
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			data[prefix+"number"] = number
		}
	}
}

// moved warns that dateadd changed a date that does not exist.
func moved(call provider.Call, adjusted bool) []contract.Problem {
	if !adjusted {
		return nil
	}
	return provider.Fail(call, client.CodeDateAdjusted, "dateutils.warning.date_adjusted", "dateutils.hint.date_adjusted", nil).Errors
}

func handleAdd(ctx context.Context, call provider.Call) contract.Outcome {
	flags, err := options(call)
	if err != nil {
		return mapError(call, err)
	}
	date, duration := argAt(call.Args, 0), rest(call.Args, 1)
	result, adjusted, err := dateadd.Add(ctx, call, date, duration, flags)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, result)
	data := fields{"date": date, "duration": duration, "result": result, "adjusted": adjusted}
	measure(data, "", result)
	return contract.Outcome{Data: data, Warnings: moved(call, adjusted)}
}

// listed answers with one result for each line. The last_ keys describe the last result.
func listed(call provider.Call, data fields, sums client.Sums) contract.Outcome {
	items, skipped := make([]fields, len(sums.Items)), 0
	for i, item := range sums.Items {
		items[i] = fields{"line": item.Line, "input": item.Input, "result": item.Result, "skipped": item.Skipped}
		if item.Skipped {
			skipped++
		} else {
			delete(data, "last_number")
			measure(data, "last_", item.Result)
		}
		provider.PrintLine(call, item.Result)
	}
	data["items"], data["count"], data["skipped_count"], data["adjusted"] = items, len(items)-skipped, skipped, sums.Adjusted
	return contract.Outcome{Data: data, Warnings: moved(call, sums.Adjusted)}
}

func handleAddList(ctx context.Context, call provider.Call) contract.Outcome {
	flags, err := options(call)
	if err != nil {
		return mapError(call, err)
	}
	path, duration := argAt(call.Args, 0), rest(call.Args, 1)
	sums, err := dateadd.AddList(ctx, call, path, duration, call.Flags["skip-invalid"] == "true", flags)
	if err != nil {
		return mapError(call, err)
	}
	return listed(call, fields{"file": path, "duration": duration}, sums)
}

func handleAddDurations(ctx context.Context, call provider.Call) contract.Outcome {
	flags, err := options(call)
	if err != nil {
		return mapError(call, err)
	}
	date, path := argAt(call.Args, 0), argAt(call.Args, 1)
	sums, err := dateadd.AddDurations(ctx, call, date, path, flags)
	if err != nil {
		return mapError(call, err)
	}
	return listed(call, fields{"file": path, "date": date}, sums)
}

func handleAddText(ctx context.Context, call provider.Call) contract.Outcome {
	flags, err := options(call)
	if err != nil {
		return mapError(call, err)
	}
	path, duration := argAt(call.Args, 0), rest(call.Args, 1)
	made, err := dateadd.AddText(ctx, call, path, duration, flags)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, strings.TrimSuffix(made.Text, "\n"))
	data := fields{"file": path, "duration": duration, "text": made.Text, "date_count": made.Dates, "ignored_count": made.Ignored, "adjusted": made.Adjusted}
	measure(data, "", made.Text)
	delete(data, "number")
	warnings := moved(call, made.Adjusted)
	if made.Ignored > 0 {
		warnings = append(warnings, contract.Problem{
			Code: client.CodePartIgnored, Message: call.Printer.N("dateutils.warning.part_ignored", made.Ignored), Hint: call.Printer.T("dateutils.hint.part_ignored"),
		})
	}
	return contract.Outcome{Data: data, Warnings: warnings}
}
