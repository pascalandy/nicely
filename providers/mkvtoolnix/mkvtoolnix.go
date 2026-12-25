// Package mkvtoolnix provides local commands that build, split, and describe Matroska and WebM files with mkvmerge.
package mkvtoolnix

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/mkvtoolnix/client"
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

// Provider registers the mkvtoolnix commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"mkvtoolnix inspect": inspect,
	"mkvtoolnix merge":   write, "mkvtoolnix append": write, "mkvtoolnix join": write, "mkvtoolnix split": split,
	"mkvtoolnix types": list, "mkvtoolnix languages": list, "mkvtoolnix stereo-modes": list,
	"mkvtoolnix audio-emphases": list, "mkvtoolnix features": list,
}}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func verb(call provider.Call) string { return strings.TrimPrefix(call.Path, "mkvtoolnix ") }

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var refused *client.RefusedError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "mkvtoolnix.error.conflict", "mkvtoolnix.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &refused):
		name := strings.ToLower(strings.TrimPrefix(string(refused.Code), "MKVTOOLNIX_"))
		return provider.Fail(call, refused.Code, "mkvtoolnix.error."+name, "mkvtoolnix.hint."+refused.Hint, fields{"Path": provider.Display(refused.Path), "Detail": i18n.Clip(refused.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "mkvtoolnix.error.invalid", "mkvtoolnix.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "mkvtoolnix.error.runtime", "mkvtoolnix.hint.runtime", nil)
}

func say(call provider.Call, id string, data fields) {
	provider.PrintLine(call, call.Printer.T("mkvtoolnix.text."+id, data))
}

// notices turns the warnings of mkvmerge into warnings of the answer.
func notices(call provider.Call, lines []string) []contract.Problem {
	var found []contract.Problem
	for _, line := range lines {
		found = append(found, provider.Fail(call, client.CodeNotice, "mkvtoolnix.warning.notice", "mkvtoolnix.hint.notice", fields{"Detail": i18n.Clip(line)}).Errors...)
	}
	return found
}

// describe gives the keys that each described file shares.
func describe(m client.Media) fields {
	return fields{
		"title": m.Title(), "duration_ms": m.DurationMS(), "tracks": m.Tracks, "attachments": m.Attachments,
		"track_count": len(m.Tracks), "video_count": m.Count("video"), "audio_count": m.Count("audio"),
		"subtitle_count": m.Count("subtitles"), "button_count": m.Count("buttons"), "attachment_count": len(m.Attachments),
		"chapter_count": m.ChapterCount(), "global_tag_count": m.GlobalTagCount(),
		"track_tag_count": m.TrackTagCount(),
	}
}

func inspect(ctx context.Context, call provider.Call) contract.Outcome {
	m, err := newClient().Inspect(ctx, call, call.Args[0])
	if err != nil {
		return failure(call, err)
	}
	say(call, "container", fields{"Container": m.Container.Type, "Tracks": len(m.Tracks)})
	for _, t := range m.Tracks {
		language, _ := t.Properties["language_ietf"].(string)
		if language == "" {
			language, _ = t.Properties["language"].(string)
		}
		say(call, "track", fields{"ID": t.ID, "Kind": t.Type, "Codec": i18n.Clip(t.Codec), "Language": i18n.Clip(language)})
	}
	if m.Truncated {
		say(call, "truncated", nil)
	}
	data := describe(m)
	data["container"], data["truncated"] = m.Container.Type, m.Truncated
	return contract.Outcome{Data: data}
}

func list(ctx context.Context, call provider.Call) contract.Outcome {
	rows, err := newClient().List(ctx, call, verb(call), call.Flags["find"])
	if err != nil {
		return failure(call, err)
	}
	id := map[string]string{"types": "type", "languages": "language", "stereo-modes": "numbered", "audio-emphases": "numbered", "features": "feature"}[verb(call)]
	for _, row := range rows {
		data := fields{}
		for key, value := range row {
			if words, ok := value.([]string); ok {
				value = strings.Join(words, " ")
			}
			data[key] = value
		}
		say(call, id, data)
	}
	if len(rows) == 0 {
		say(call, "none", nil)
	}
	return contract.Outcome{Data: fields{"count": len(rows), "items": rows}}
}
