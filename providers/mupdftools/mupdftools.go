// Package mupdftools gives ncly the document jobs of MuPDF, backed by mutool.
package mupdftools

import (
	"embed"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the mupdftools commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"mupdftools render-page":       writing(renderPage),
		"mupdftools draw-svg":          writing(drawSVG),
		"mupdftools extract-text":      writing(extractText),
		"mupdftools read-scan":         writing(readScan),
		"mupdftools convert":           writing(convert),
		"mupdftools trace-pages":       writing(tracePages),
		"mupdftools audit-size":        writing(auditSize),
		"mupdftools clean":             writing(clean),
		"mupdftools merge":             writing(merge),
		"mupdftools bake":              writing(bake),
		"mupdftools split-poster":      writing(splitPoster),
		"mupdftools recolor":           writing(recolor),
		"mupdftools trim":              writing(trim),
		"mupdftools create":            writing(create),
		"mupdftools encrypt":           writing(encrypt),
		"mupdftools decrypt":           writing(decrypt),
		"mupdftools sign":              writing(sign),
		"mupdftools clear-signatures":  writing(clearSignatures),
		"mupdftools extract-resource":  writing(extractResource),
		"mupdftools extract-stream":    writing(extractStream),
		"mupdftools run-script":        writing(runScript),
		"mupdftools list-pages":        listPages,
		"mupdftools list-resources":    listResources,
		"mupdftools list-layers":       listLayers,
		"mupdftools search":            search,
		"mupdftools show-object":       showObject,
		"mupdftools show-part":         showPart,
		"mupdftools check-signatures":  checkSignatures,
		"mupdftools fingerprint-pages": fingerprintPages,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }
