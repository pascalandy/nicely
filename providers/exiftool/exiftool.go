// Package exiftool reads and writes the metadata of local files with ExifTool.
package exiftool

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/exiftool/client"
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

// Provider registers the ExifTool commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"exiftool read":     handleRead,
		"exiftool format":   handleFormat,
		"exiftool compare":  handleCompare,
		"exiftool list":     handleList,
		"exiftool export":   writes(export),
		"exiftool plot":     writes(plot),
		"exiftool dump":     writes(dump),
		"exiftool extract":  writes(extract),
		"exiftool set":      writes(set),
		"exiftool strip":    writes(strip),
		"exiftool copy":     writes(copyTags),
		"exiftool shift":    writes(shift),
		"exiftool geotag":   writes(geotag),
		"exiftool import":   writes(importTags),
		"exiftool sidecar":  writes(sidecar),
		"exiftool create":   writes(create),
		"exiftool rename":   writes(rename),
		"exiftool database": writes(database),
		"exiftool restore":  writes(restore),
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if !errors.As(err, &typed) {
		return provider.Fail(call, contract.Runtime, "exiftool.error.runtime", "exiftool.hint.runtime", fields{"Value": ""})
	}
	return provider.Fail(call, typed.Code, "exiftool.error."+typed.Reason, "exiftool.hint."+typed.Reason, fields{"Value": provider.Display(i18n.Clip(typed.Value))})
}

func on(call provider.Call, name string) bool { return call.Flags[name] == "true" }

func option(call provider.Call, name, fallback string) string {
	if value, ok := call.Flags[name]; ok {
		return value
	}
	return fallback
}

func arg(call provider.Call, i int) string {
	if i >= len(call.Args) {
		return ""
	}
	return call.Args[i]
}

// plain keeps a value of a file from controlling the terminal.
func plain(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}

func query(call provider.Call, inputs []string) client.Query {
	return client.Query{
		Inputs: inputs, Tags: call.Lists["tag"], Extensions: call.Lists["extension"], DateFormat: call.Flags["date-format"],
		Numeric: on(call, "numeric"), Embedded: on(call, "embedded"), Recurse: on(call, "recurse"),
	}
}

func handleRead(ctx context.Context, call provider.Call) contract.Outcome {
	files, err := newClient().Read(ctx, call, query(call, call.Args))
	if err != nil {
		return mapError(call, err)
	}
	items, count := []fields{}, 0
	for _, file := range files {
		items = append(items, fields{"path": file.Path, "tags": file.Tags})
		count += len(file.Tags)
		provider.PrintLine(call, call.Printer.N("exiftool.text.file", len(file.Tags), fields{"Path": provider.Display(file.Path)}))
		for _, key := range slices.Sorted(maps.Keys(file.Tags)) {
			provider.PrintLine(call, "  "+key+": "+plain(fmt.Sprint(file.Tags[key])))
		}
	}
	return contract.Outcome{Data: fields{"files": items, "file_count": len(items), "tag_count": count}}
}

func handleFormat(ctx context.Context, call provider.Call) contract.Outcome {
	var inputs []string
	if len(call.Args) > 1 {
		inputs = call.Args[1:]
	}
	lines, err := newClient().Format(ctx, call, arg(call, 0), query(call, inputs))
	if err != nil {
		return mapError(call, err)
	}
	for _, line := range lines {
		provider.PrintLine(call, plain(line))
	}
	return contract.Outcome{Data: fields{"lines": lines, "line_count": len(lines)}}
}

func handleCompare(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := newClient().Compare(ctx, call, arg(call, 0), arg(call, 1), call.Lists["tag"])
	if err != nil {
		return mapError(call, err)
	}
	items := []fields{}
	provider.PrintLine(call, call.Printer.N("exiftool.text.differences", len(found)))
	for _, d := range found {
		items = append(items, fields{"group": d.Group, "tag": d.Tag, "left": d.Left, "right": d.Right})
		provider.PrintLine(call, "  "+d.Group+":"+d.Tag+": "+side(d.Left)+" | "+side(d.Right))
	}
	return contract.Outcome{Data: fields{"identical": len(found) == 0, "difference_count": len(found), "differences": items}}
}

func side(value *string) string {
	if value == nil {
		return "-"
	}
	return plain(*value)
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	kind := option(call, "kind", "tags")
	values, err := newClient().List(ctx, call, kind, call.Flags["group"], call.Flags["family"])
	if err != nil {
		return mapError(call, err)
	}
	for _, value := range values {
		provider.PrintLine(call, value)
	}
	return contract.Outcome{Data: fields{"kind": kind, "values": values, "value_count": len(values)}}
}
