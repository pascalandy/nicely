package provider

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/spf13/cobra"
)

// loaded is a provider whose manifest and catalogs were read.
type loaded struct {
	Provider
	manifest contract.Manifest
	catalogs *i18n.Catalogs
}

// loadError carries a translated provider load failure for Check and --verbose.
type loadError struct {
	id      string
	data    map[string]any
	outside error
}

func (e *loadError) render(p *i18n.Printer) string {
	if e.id != "" {
		return p.T(e.id, e.data)
	}
	return p.T("provider.catalogs_failed", map[string]any{"Detail": i18n.OutsideError(e.outside)})
}

func (e *loadError) Error() string {
	return strings.TrimSuffix(e.render(resolveHelperPrinter(nil)), ".")
}

// load reads the manifest and catalogs, then checks the handlers.
func load(e Provider) (loaded, error) {
	l := loaded{Provider: e}
	var err error
	if l.manifest, err = contract.ParseManifest(e.Manifest, ""); err != nil {
		return l, ruleError(err, "manifest.toml")
	}
	locales, err := fs.Sub(e.Locales, "locales")
	if err != nil {
		return l, &loadError{outside: err}
	}
	own, err := i18n.Load(locales)
	if err != nil {
		return l, &loadError{outside: err}
	}
	if err := l.manifest.CheckCatalog(own.Has); err != nil {
		return l, ruleError(err, "locales/en.toml")
	}
	if l.catalogs, err = i18n.Load(i18n.Locales(), locales); err != nil {
		return l, &loadError{outside: err}
	}
	for _, c := range l.manifest.Commands {
		path := strings.Join(c.Path, " ")
		if l.manifest.Runs(c) && e.Handlers[path] == nil {
			return l, &loadError{id: "provider.missing_handler", data: map[string]any{"Path": path}}
		}
	}
	for path := range e.Handlers {
		if c, found := l.manifest.Command(path); !found || !l.manifest.Runs(c) {
			return l, &loadError{id: "provider.orphan_handler", data: map[string]any{"Path": path}}
		}
	}
	return l, nil
}

// ruleError wraps a contract rule with its repository file name.
func ruleError(err error, file string) error {
	var rule *contract.RuleError
	if !errors.As(err, &rule) {
		return err
	}
	data := map[string]any{"File": file}
	maps.Copy(data, rule.Data)
	id := rule.Rule
	// load takes the domain from the manifest, so this rule means its name is invalid.
	if id == "extension.domain" {
		id = "extension.domain_name"
	}
	return &loadError{id: id, data: data}
}

// Check reports what Main would refuse.
// It also checks the catalog rules of SDK in contract.md and requires a skill's name to equal the slug.
// Every Go provider has a test that calls it.
func Check(e Provider) error {
	l, err := load(e)
	if err != nil {
		return err
	}
	locales, err := fs.Sub(e.Locales, "locales")
	if err != nil {
		return err
	}
	if err := i18n.CheckCatalogs(locales, l.manifest.Slug()); err != nil {
		return err
	}
	return checkSkill(e.Skill, l.manifest.Slug())
}

// checkSkill validates the skill and requires its name to equal the slug.
// An agent can then go from the provider root to its skill without a lookup.
func checkSkill(skill fs.FS, slug string) error {
	if skill == nil {
		return nil
	}
	data, err := fs.ReadFile(skill, "skill/SKILL.md")
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	fm, err := ParseSkill(data)
	if err != nil {
		return fmt.Errorf("skill/SKILL.md: %w", err)
	}
	if fm.Name != slug {
		return fmt.Errorf("skill/SKILL.md: the skill is named %q, not after the slug %q", fm.Name, slug)
	}
	return nil
}

// broken answers RUNTIME for a provider that does not match its manifest.
// With --verbose, the translated reason prints first on stderr.
func broken(reason error, args []string, stdout, stderr *os.File) int {
	sdk, err := i18n.Load(i18n.Locales())
	if err != nil {
		return int(contract.ExitRuntime)
	}
	root := &cobra.Command{Use: "ncly"}
	command.AddGlobalFlags(root, sdk.Printer("en"))
	g := command.Resolve(command.Scan(root, args))
	p := sdk.Printer(g.Lang)
	if g.Verbose {
		var le *loadError
		if errors.As(reason, &le) {
			_, _ = fmt.Fprintln(stderr, le.render(p))
		} else {
			_, _ = fmt.Fprintln(stderr, p.T("provider.catalogs_failed", map[string]any{"Detail": i18n.OutsideError(reason)}))
		}
	}
	problem := contract.Problem{Code: contract.Runtime, Message: p.T("outcome.extension_broken"), Hint: p.T("outcome.extension_broken_hint")}
	return command.Report(p, g, contract.Core, contract.Outcome{Errors: []contract.Problem{problem}}, stdout, stderr)
}
