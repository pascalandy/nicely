// Package mediainfo provides local commands that describe media files with MediaInfo.
package mediainfo

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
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

// Provider registers the mediainfo commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"mediainfo inspect": inspect, "mediainfo query": query, "mediainfo template": template,
	"mediainfo report": write, "mediainfo graph": write, "mediainfo trace": write, "mediainfo cover": write, "mediainfo program": write,
	"mediainfo parameters": parameters, "mediainfo formats": formats,
}}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func failure(call provider.Call, err error) contract.Outcome {
	var decided *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var unknown *client.NotRecognizedError
	var empty *client.NoContentError
	var program *client.ProgramError
	var remote *client.RemoteError
	var invalid *client.InvalidError
	fail := func(code contract.Code, name, hint, path string) contract.Outcome {
		return provider.Fail(call, code, "mediainfo.error."+name, "mediainfo.hint."+hint, fields{"Path": provider.Display(path)})
	}
	switch {
	case errors.As(err, &decided):
		return decided.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return fail(client.CodeOutputConflict, "conflict", "conflict", conflict.Path)
	case errors.As(err, &unknown):
		return fail(client.CodeNotRecognized, "not-recognized", "not-recognized", unknown.Path)
	case errors.As(err, &empty):
		return fail(client.CodeNoContent, "no-content", "no-content-"+empty.Hint, empty.Path)
	case errors.As(err, &remote):
		return fail(client.CodeRemoteReference, "remote", "remote", remote.Path)
	case errors.As(err, &program):
		known := strings.Trim(fmt.Sprint(program.Known), "[]")
		return provider.Fail(call, client.CodeProgramNotFound, "mediainfo.error.program", "mediainfo.hint.program-list", fields{"Path": provider.Display(program.Path), "Program": program.Program, "Known": i18n.Clip(known)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "mediainfo.error.invalid", "mediainfo.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "mediainfo.error.runtime", "mediainfo.hint.runtime", nil)
}

func say(call provider.Call, id string, data fields) {
	provider.PrintLine(call, call.Printer.T("mediainfo.text."+id, data))
}

func sayTruncated(call provider.Call, m client.Media) {
	if m.Truncated {
		say(call, "truncated", nil)
	}
}

func inspect(ctx context.Context, call provider.Call) contract.Outcome {
	m, err := newClient().Inspect(ctx, call, call.Args[0], call.Flags["full"] == "true", call.Flags["parse-speed"])
	if err != nil {
		return failure(call, err)
	}
	for _, s := range m.Streams {
		name, _ := s["Format"].(string)
		kind, _ := s["@type"].(string)
		say(call, "stream", fields{"Kind": kind, "Format": i18n.Clip(name)})
	}
	sayTruncated(call, m)
	if m.BlockedReferences > 0 {
		say(call, "blocked", fields{"References": m.BlockedReferences})
	}
	data := fields{
		"format": m.Format, "streams": m.Streams, "field_count": m.Fields, "file_size": m.FileSize, "duration_ms": m.DurationMS,
		"truncated": m.Truncated, "conformance_errors": m.ConformanceErrors, "blocked_references": m.BlockedReferences,
	}
	for _, kind := range client.Kinds[1:] {
		data[strings.ToLower(kind)+"_count"] = m.Counts[kind]
	}
	return contract.Outcome{Data: data}
}

func query(ctx context.Context, call provider.Call) contract.Outcome {
	streams, m, err := newClient().Query(ctx, call, call.Args[0], call.Flags["section"], call.Lists["field"])
	if err != nil {
		return failure(call, err)
	}
	values := 0
	for i, s := range streams {
		for _, field := range call.Lists["field"] {
			if s[field] != "" {
				values++
			}
			say(call, "value", fields{"Stream": i + 1, "Field": field, "Value": i18n.Clip(s[field])})
		}
	}
	sayTruncated(call, m)
	return contract.Outcome{Data: fields{
		"section": call.Flags["section"], "stream_count": len(streams), "value_count": values, "streams": streams,
		"truncated": m.Truncated, "conformance_errors": m.ConformanceErrors,
	}}
}

func template(ctx context.Context, call provider.Call) contract.Outcome {
	text, m, err := newClient().Template(ctx, call, call.Args[0], call.Args[1])
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, text)
	return contract.Outcome{Data: fields{"text": text, "bytes": len(text), "truncated": m.Truncated, "conformance_errors": m.ConformanceErrors}}
}

func parameters(ctx context.Context, call provider.Call) contract.Outcome {
	list, err := newClient().Parameters(ctx, call, call.Flags["section"])
	if err != nil {
		return failure(call, err)
	}
	for _, p := range list {
		say(call, "parameter", fields{"Section": p.Section, "Name": p.Name})
	}
	return contract.Outcome{Data: fields{"count": len(list), "parameters": list}}
}

func formats(ctx context.Context, call provider.Call) contract.Outcome {
	list, err := newClient().OutputFormats(ctx, call)
	if err != nil {
		return failure(call, err)
	}
	for _, f := range list {
		say(call, "format", fields{"Name": f.Name, "Description": f.Description})
	}
	return contract.Outcome{Data: fields{"count": len(list), "formats": list}}
}
