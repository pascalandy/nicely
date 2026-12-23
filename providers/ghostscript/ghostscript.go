// Package ghostscript provides bounded local document commands through Nicely, backed by Ghostscript (gs).
package ghostscript

import (
	"embed"
	"strconv"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the ghostscript commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ghostscript render-page":       handleRenderPage,
		"ghostscript rewrite-pdf":       handleRewritePDF,
		"ghostscript extract-text":      handleExtractText,
		"ghostscript validate-document": handleValidateDocument,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}

// intFlag reads an integer flag, or the default when the caller names none.
func intFlag(call provider.Call, name string, def int) (int, error) {
	raw := call.Flags[name]
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, &client.UsageError{HintKey: name, MsgKey: "invalid_flag", Flag: name, Detail: "invalid --" + name + " value"}
	}
	return n, nil
}

func parseFormat(call provider.Call) (client.RenderFormat, error) {
	switch raw := call.Flags["format"]; raw {
	case "", "png":
		return client.FormatPNG, nil
	case "jpeg":
		return client.FormatJPEG, nil
	default:
		return "", &client.UsageError{HintKey: "format", MsgKey: "unsupported_format", Value: raw, Detail: "unsupported --format value: " + raw}
	}
}

// parseSettings returns the PDF preset of the call, which is default when the caller names none.
func parseSettings(call provider.Call) string {
	if raw := call.Flags["settings"]; raw != "" {
		return raw
	}
	return "default"
}
