// Package standalone is the fixture provider repository of the test kit.
// It is one Go module outside Nicely, laid out as Provider repository in
// contract.md says. Its go test runs sdk/providertest.
package standalone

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

// Provider is the standalone provider, which cmd/ncly-standalone runs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"standalone tally": tally,
		"standalone fetch": fetch,
	},
}
