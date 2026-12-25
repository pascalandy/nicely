// Package jrnl writes, searches, exports, and imports plain-text jrnl journals through Nicely.
package jrnl

import (
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/jrnl/client"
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

// Provider registers the jrnl commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"jrnl add":    handleAdd,
		"jrnl import": handleImport,
		"jrnl export": handleExport,
		"jrnl split":  handleSplit,
		"jrnl search": handleSearch,
		"jrnl tags":   counting("tags", "tag", tool.Tags),
		"jrnl dates":  counting("dates", "date", tool.Dates),
		"jrnl list":   handleList,
	},
}

type fields = map[string]any

var tool = client.Client{Manifest: manifest}

var subjectMessages = map[contract.Code]string{
	client.CodeFileNotFound:       "file_not_found",
	client.CodePermissionDenied:   "permission_denied",
	client.CodeInvalidConfig:      "invalid_config",
	client.CodeUnknownJournal:     "unknown_journal",
	client.CodeUnsupportedJournal: "unsupported_journal",
	client.CodeInvalidJournal:     "invalid_journal",
	client.CodeDateNotRead:        "date_not_read",
	client.CodeTextChanged:        "text_changed",
	client.CodeUnsafeRewrite:      "unsafe_rewrite",
	client.CodeNoEntries:          "no_entries",
	client.CodeStarredXML:         "starred_xml",
	client.CodeLossyFormat:        "lossy_format",
	client.CodeOutputConflict:     "output_conflict",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var subject *client.SubjectError
	if errors.As(err, &subject) {
		if name, ok := subjectMessages[subject.Code]; ok {
			return provider.Fail(call, subject.Code, "jrnl.error."+name, "jrnl.hint."+name, fields{"Subject": provider.Display(subject.Subject)})
		}
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "jrnl.error.usage", "jrnl.hint."+usage.Field, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "jrnl.error.runtime", "jrnl.hint.runtime", nil)
}

func source(call provider.Call) client.Source {
	from := client.Source{Config: call.Flags["config"], Journal: call.Flags["journal"]}
	if from.Journal == "" {
		from.Journal = "default"
	}
	return from
}

func filter(call provider.Call) client.Filter {
	on := func(name string) bool { return call.Flags[name] == "true" }
	return client.Filter{
		From: call.Flags["from"], To: call.Flags["to"], On: call.Flags["on"],
		Month: call.Flags["month"], Day: call.Flags["day"], Year: call.Flags["year"], Limit: call.Flags["limit"],
		Tags: call.Lists["tag"], ExcludeTags: call.Lists["exclude-tag"], Contains: call.Lists["contains"],
		MatchAll: on("match-all"), Starred: on("starred"), NotStarred: on("not-starred"), Tagged: on("tagged"), NotTagged: on("not-tagged"),
	}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
