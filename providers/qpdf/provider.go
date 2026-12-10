// Package qpdf is the external provider that distills qpdf, the PDF
// transformation program. Its handlers check the call, then run one job of
// providers/qpdf/client, the one module that runs qpdf. It imports only
// sdk/ and its client, and installs as ncly-qpdf with its manifest,
// catalogs, and skill beside it.
package qpdf

import (
	"embed"

	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider is the qpdf provider, which cmd/ncly-qpdf runs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: guarded(map[string]provider.Handler{
		"qpdf check":                check,
		"qpdf linearization check":  linearizationCheck,
		"qpdf linearization show":   linearizationShow,
		"qpdf encryption show":      encryptionShow,
		"qpdf encryption status":    encryptionStatus,
		"qpdf encryption add":       encryptionAdd,
		"qpdf encryption remove":    encryptionRemove,
		"qpdf encryption copy":      encryptionCopy,
		"qpdf password check":       passwordCheck,
		"qpdf pages count":          pagesCount,
		"qpdf pages list":           pagesList,
		"qpdf pages select":         pagesSelect,
		"qpdf pages split":          pagesSplit,
		"qpdf pages rotate":         pagesRotate,
		"qpdf pages overlay":        layer(false),
		"qpdf pages underlay":       layer(true),
		"qpdf xref list":            xrefList,
		"qpdf object show":          objectShow,
		"qpdf object stream":        objectStream,
		"qpdf attachment list":      attachmentList,
		"qpdf attachment extract":   attachmentExtract,
		"qpdf attachment add":       attachmentAdd,
		"qpdf attachment remove":    attachmentRemove,
		"qpdf attachment copy":      attachmentCopy,
		"qpdf json export":          jsonExport,
		"qpdf json import":          jsonImport,
		"qpdf json update":          jsonUpdate,
		"qpdf labels set":           labelsSet,
		"qpdf labels remove":        simple(switchJob("--remove-page-labels")),
		"qpdf rewrite":              rewrite,
		"qpdf images optimize":      imagesOptimize,
		"qpdf images externalize":   imagesExternalize,
		"qpdf annotations flatten":  annotationsFlatten,
		"qpdf appearances generate": simple(switchJob("--generate-appearances")),
		"qpdf form remove":          simple(switchJob("--remove-acroform")),
		"qpdf metadata remove":      metadataRemove,
		"qpdf structure remove":     simple(switchJob("--remove-structure")),
	}),
}
