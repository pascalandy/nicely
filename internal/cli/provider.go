package cli

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	sdkprovider "github.com/pascalandy/nicely/sdk/provider"
	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

// provider is a bundled provider, or an installed one that discovery
// found. It keeps its slug when it cannot run, so that a
// broken one is reported instead of hidden by a later one.
type provider struct {
	domain string
	slug   string
	// path is where discovery found the executable, links unresolved. A
	// bundled provider runs from the binary of ncly itself.
	path     string
	bundled  bool
	manifest contract.Manifest
	catalogs *i18n.Catalogs
	// broken names the rule that keeps the provider from running, about
	// file. It is nil for a valid provider.
	broken *contract.RuleError
	file   string
}

// root retains the identity words even when the manifest cannot load.
func (e *provider) root() []string { return strings.Split(e.slug, "-") }

const executablePrefix = "ncly-"

// host finds the providers of one run: first the bundled ones, then those
// of the folders of searchPath. A bundled one wins over any other of the
// same domain.
type host struct {
	bundled []*provider
	dirs    []string
}

func newHost(bundled []sdkprovider.Provider) host {
	h := host{dirs: searchPath()}
	for _, b := range bundled {
		h.bundled = append(h.bundled, loadBundled(b))
	}
	return h
}

// reserved reports whether no installed provider may take the domain:
// core's names, and those of the bundled providers.
func (h host) reserved(domain string) bool {
	return !contract.IsDomain(domain) || slices.Contains(reservedNames, domain) ||
		slices.ContainsFunc(h.bundled, func(e *provider) bool { return e.domain == domain })
}

// searchPath returns the folders where providers live, in the order that
// discovery reads them. The extensions folder of the data folder comes
// first, then each absolute folder of PATH.
func searchPath() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	if data := config.Locate(home, os.LookupEnv).Data; data != "" {
		dirs = append(dirs, filepath.Join(data, "extensions"))
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// selected resolves duplicate slugs and whole-domain precedence before
// reading external manifests or catalogs.
func (h host) selected() []*provider {
	found := map[string]*provider{}
	for _, e := range h.bundled {
		found[e.slug] = e
	}
	for _, dir := range h.dirs {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			slug, ok := strings.CutPrefix(entry.Name(), executablePrefix)
			e := &provider{slug: slug}
			e.domain = e.root()[0]
			if !ok || !contract.IsSlug(slug) || found[slug] != nil || h.reserved(e.domain) {
				continue
			}
			if path := filepath.Join(dir, entry.Name()); isExecutable(path) {
				e.path = path
				found[slug] = e
			}
		}
	}
	var all []*provider
	for _, slug := range slices.Sorted(maps.Keys(found)) {
		e := found[slug]
		if slug == e.domain || found[e.domain] == nil {
			all = append(all, e)
		}
	}
	return all
}

// all reads every selected provider for inventory listings.
func (h host) all() []*provider { return loadSelected(h.selected()) }

// maxLoads bounds the providers that loadSelected reads together. Each one
// opens files, and a refused open would mark a valid provider as broken.
const maxLoads = 8

// loadSelected reads the manifests and catalogs of the installed providers
// together, because help, describe, and completion wait for all of them.
func loadSelected(selected []*provider) []*provider {
	slots := make(chan struct{}, maxLoads)
	var wg sync.WaitGroup
	for i, e := range selected {
		if e.bundled {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			selected[i] = loadProvider(e.slug, e.path)
		})
	}
	wg.Wait()
	return selected
}

// isExecutable reports whether path is a regular file, or a link to one,
// that the user may execute.
func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && unix.Access(path, unix.X_OK) == nil
}

// loadProvider reads the manifest and the catalogs beside the executable.
// It never starts the provider.
func loadProvider(slug, path string) *provider {
	e := &provider{slug: slug, path: path, file: path + ".toml"}
	e.domain = e.root()[0]
	data, err := os.ReadFile(e.file)
	if err != nil {
		e.broken = reason(err)
		return e
	}
	locales := path + ".locales"
	e.load(data, os.DirFS(locales), filepath.Join(locales, "en.toml"))
	return e
}

// loadBundled reads the manifest and the catalogs that a bundled provider
// embeds. It runs from the binary of ncly, under its own name.
func loadBundled(b sdkprovider.Provider) *provider {
	self, _ := os.Executable()
	e := &provider{path: self, bundled: true, file: "manifest.toml"}
	locales, err := fs.Sub(b.Locales, "locales")
	if err != nil {
		e.broken = reason(err)
		return e
	}
	e.load(b.Manifest, locales, "locales/en.toml")
	e.domain = e.manifest.Domain
	e.slug = e.manifest.Slug()
	return e
}

// load checks the manifest, then the catalogs, and keeps the first rule that
// they break, about the file that breaks it.
func (e *provider) load(manifest []byte, locales fs.FS, catalog string) {
	var err error
	if e.manifest, err = contract.ParseManifest(manifest, e.slug); err != nil {
		e.broken = reason(err)
		return
	}
	e.file = catalog
	if e.catalogs, err = i18n.Load(locales); err != nil {
		e.broken = reason(err)
		return
	}
	if err := e.manifest.CheckCatalog(e.catalogs.Has); err != nil {
		e.broken = reason(err)
	}
}

// reason turns the error of a manifest or a catalog into the rule it breaks.
func reason(err error) *contract.RuleError {
	var (
		rule    *contract.RuleError
		catalog *i18n.CatalogError
	)
	switch {
	case errors.As(err, &rule):
		return rule
	case errors.As(err, &catalog) && catalog.Line > 0:
		return &contract.RuleError{Rule: "extension.file_syntax", Data: map[string]any{"Line": catalog.Line}}
	case errors.Is(err, fs.ErrNotExist):
		return &contract.RuleError{Rule: "extension.file_missing"}
	case errors.Is(err, fs.ErrPermission):
		return &contract.RuleError{Rule: "extension.file_unreadable"}
	}
	return &contract.RuleError{Rule: "extension.file_invalid"}
}

// invalid reports why a provider cannot run, as EXTENSION_INVALID.
func (e *provider) invalid(p *i18n.Printer) contract.Problem {
	file := e.file
	if filepath.IsAbs(file) {
		file, _ = filepath.Rel(filepath.Dir(e.path), file)
	}
	data := map[string]any{"File": file}
	maps.Copy(data, e.broken.Data)
	return contract.Problem{
		Code:    contract.ProviderInvalid,
		Message: p.T("extension.invalid", map[string]any{"Domain": e.slug, "Reason": p.T(e.broken.Rule, data)}),
		Hint:    p.T("extension.invalid_hint", map[string]any{"Path": e.path}),
	}
}

// providerGroup is the group of the root's help that lists providers.
const providerGroup = "providers"

// addProviders adds the commands of each valid provider under the root,
// with the provider's text in the language that g requests.
func addProviders(root *cobra.Command, p *i18n.Printer, g command.Globals, providers []*provider) {
	lang := g.Lang
	root.AddGroup(&cobra.Group{ID: providerGroup, Title: p.T("help.extensions")})
	for _, group := range sharedGroups(p, providers) {
		c := command.Build(p, p, group.declaration, nil)
		c.Short = group.Summary
		c.GroupID = providerGroup
		root.AddCommand(c)
	}
	for _, e := range providers {
		if e.broken != nil {
			continue
		}
		providerRoot := command.AddManifest(root, p, e.catalogs.Printer(lang), e.manifest, func(d contract.Command) func(*cobra.Command, []string) error {
			return func(c *cobra.Command, args []string) error {
				// A dry run and a status command without --live send no
				// request, so core reads no key for them, as Grants in
				// contract.md defines.
				dryRun, _ := c.Flags().GetBool(contract.DryRunFlag.Name)
				live, _ := c.Flags().GetBool("live")
				return &call{
					provider: e,
					kind:     d.Result.Kind,
					args:     canonicalArgs(e.manifest, d, c, args),
					services: d.Requires.Keys,
					readKeys: !dryRun && (!d.Doctor || live),
				}
			}
		})
		if e.manifest.Name == "" {
			providerRoot.GroupID = providerGroup
		}
		for _, d := range e.manifest.Commands {
			addValuesCompletion(root, d, func(from contract.ValuesFrom, prefix string) []cobra.Completion {
				return completeValues(providers, g, from, prefix)
			})
		}
	}
}
