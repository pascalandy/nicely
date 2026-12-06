package cli

import (
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/i18n"
)

func providerEntries(p *i18n.Printer, lang string, providers []*provider) []entry {
	all := sharedGroups(p, providers)
	for _, e := range providers {
		if e.broken != nil {
			continue
		}
		text := e.catalogs.Printer(lang)
		for _, d := range e.manifest.Commands {
			en := entry{
				Path: strings.Join(d.Path, " "), Summary: text.T(d.Summary), Source: sourceProvider,
				declaration: d, text: text, group: !e.manifest.Runs(d), requirements: e.manifest.Requirements, keys: e.manifest.Keys,
			}
			if e.bundled {
				en.Source = sourceBundled
			}
			if slices.Equal(d.Path, e.manifest.Root()) {
				en.Skill = e.skill()
			}
			all = append(all, en)
		}
	}
	return all
}

// skill returns the slug-named sidecar beside the discovered executable.
// A bundled provider or an absent skill returns nil.
func (e *provider) skill() *string {
	if e.bundled {
		return nil
	}
	folder := e.path + ".skill"
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return nil
	}
	return &folder
}
