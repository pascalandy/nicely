// Package hunspell checks, corrects, and analyzes the spelling of local text files through Nicely.
package hunspell

import (
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/hunspell/client"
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

// Provider registers the hunspell commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"hunspell check":        handleCheck,
		"hunspell list":         listing("words", client.Misspelled),
		"hunspell accepted":     listing("words", client.Accepted),
		"hunspell lines":        handleLines,
		"hunspell entries":      handleEntries,
		"hunspell locate":       handleLocate,
		"hunspell sed-script":   handleSedScript,
		"hunspell stem":         reading("stems", "-s"),
		"hunspell analyze":      reading("analyses", "-m"),
		"hunspell trace":        handleTrace,
		"hunspell suffixes":     handleSuffixes,
		"hunspell dictionaries": handleDictionaries,
		"hunspell fix":          handleFix,
		"hunspell learn":        handleLearn,
	},
}

type fields = map[string]any

var hunspell = client.Client{Manifest: manifest}

var subjectMessages = map[contract.Code]string{
	client.CodeFileNotFound:       "file_not_found",
	client.CodePermissionDenied:   "permission_denied",
	client.CodeInvalidText:        "invalid_text",
	client.CodeInvalidDocument:    "invalid_document",
	client.CodeUnsupportedFormat:  "unsupported_format",
	client.CodeEmptyInput:         "empty_input",
	client.CodeNotOneWord:         "not_one_word",
	client.CodeDictionaryNotFound: "dictionary_not_found",
	client.CodeInvalidDictionary:  "invalid_dictionary",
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
			return provider.Fail(call, subject.Code, "hunspell.error."+name, "hunspell.hint."+name,
				fields{"Subject": provider.Display(subject.Subject), "Line": subject.Line})
		}
	}
	var old *client.OldVersionError
	if errors.As(err, &old) {
		return provider.Fail(call, contract.PrereqMissing, "hunspell.error.old_version", "hunspell.hint.old_version", fields{"Version": old.Found})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "hunspell.error.usage", "hunspell.hint."+usage.Field,
			fields{"Detail": i18n.Clip(usage.Detail), "Formats": strings.Join(client.Formats, ", ")})
	}
	return provider.Fail(call, contract.Runtime, "hunspell.error.runtime", "hunspell.hint.runtime", nil)
}

func options(call provider.Call) client.Options {
	return client.Options{
		Dictionary:      call.Flags["dictionary"],
		Personal:        call.Flags["personal"],
		Format:          call.Flags["format"],
		Rare:            call.Flags["rare"] == "true",
		CheckURL:        call.Flags["check-url"] == "true",
		CheckApostrophe: call.Flags["check-apostrophe"] == "true",
		FirstField:      call.Flags["first-field"] == "true",
	}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// answer adds the warning about characters that the dictionary encoding lacks.
func answer(call provider.Call, data fields, lost bool) contract.Outcome {
	out := contract.Outcome{Data: data}
	if lost {
		out.Warnings = provider.Fail(call, client.CodeUnsupportedCharacters,
			"hunspell.warning.unsupported_characters", "hunspell.hint.unsupported_characters", nil).Errors
	}
	return out
}
