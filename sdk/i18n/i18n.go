// Package i18n looks up the text that ncly and its providers show a human
// in their message catalogs. It formats numbers, sizes, and dates for the
// active language. Every English catalog entry carries a description that
// tells a translator where the text appears.
//
// Send every string that a human reads through a catalog. Name each ID
// <domain>.<thing>, and never reuse an ID for a new meaning. Give every
// message that holds a number its plural forms. Send such a message through
// N, Size, or Duration: T always shows its other form, and the test binary
// of cmd/ncly refuses it. Format numbers, sizes, durations, and dates through
// this package, and let translated text set its own width. Pass a value from
// the command line or a variable through Clip before a message that refuses
// it quotes it.
package i18n

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/nicksnyder/go-i18n/v2/i18n/template"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

//go:embed locales/*.toml
var locales embed.FS

// Locales returns the SDK's own catalogs: the text that the SDK renders,
// such as help pages, usage errors, and outcome summaries.
func Locales() fs.FS {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		panic(err)
	}
	return sub
}

// PluralGuard, when true, makes Printer.T panic on a message with a one form
// in any loaded language, and name its ID. T passes no count, so it shows the
// other form. Only the test binary of cmd/ncly sets it, so a scenario fails
// where such a call runs, even with the ID in a variable. See #234.
var PluralGuard bool

type catalogFile struct {
	fsys fs.FS
	name string
}

// Catalogs holds the catalogs of one or more owners, such as the SDK and
// core, or the SDK and a provider. Each owner has one file per language,
// named after its tag, such as en.toml or fr-CA.toml. Each owner's en
// catalog is required. Other languages and the pseudo-locale load lazily.
// Catalogs is safe for concurrent use.
type Catalogs struct {
	enBundle *goi18n.Bundle
	enMsgs   []*goi18n.Message
	tags     []language.Tag // available languages discovered by filename, en first
	files    map[language.Tag][]catalogFile
	en       map[string]bool

	mu      sync.RWMutex
	bundles map[language.Tag]*goi18n.Bundle
	loaded  map[language.Tag]bool
	plural  map[string]bool // IDs with a one form in any loaded language
}

// CatalogError reports an en catalog that is missing, unreadable, or not a
// catalog. Line is 0 when the parser does not say where.
type CatalogError struct {
	File string
	Line int
	Err  error
}

func (e *CatalogError) Error() string { return fmt.Sprintf("%s: %v", e.File, e.Err) }

func (e *CatalogError) Unwrap() error { return e.Err }

// Load reads en.toml at the top of each folder and indexes other catalog
// filenames without reading them. A requested translation loads lazily on
// first Printer call. An unreadable translation is skipped, so its entries
// fall back to en. The owners' IDs never overlap, so folder order does not
// matter.
func Load(folders ...fs.FS) (*Catalogs, error) {
	enBundle := goi18n.NewBundle(language.English)
	enBundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	c := &Catalogs{
		enBundle: enBundle,
		tags:     []language.Tag{language.English},
		files:    map[language.Tag][]catalogFile{},
		en:       map[string]bool{},
		bundles:  map[language.Tag]*goi18n.Bundle{language.English: enBundle},
		loaded:   map[language.Tag]bool{language.English: true},
		plural:   map[string]bool{},
	}
	for _, fsys := range folders {
		en, err := enBundle.LoadMessageFileFS(fsys, "en.toml")
		if err != nil {
			e := &CatalogError{File: "en.toml", Err: err}
			var parse toml.ParseError
			if errors.As(err, &parse) {
				e.Line = parse.Position.Line
			}
			return nil, e
		}
		for _, m := range en.Messages {
			if err := checkMessage(m); err != nil {
				return nil, &CatalogError{File: "en.toml", Err: err}
			}
			c.en[m.ID] = true
			if m.One != "" {
				c.plural[m.ID] = true
			}
			c.enMsgs = append(c.enMsgs, m)
		}
		names, _ := fs.Glob(fsys, "*.toml")
		for _, name := range names {
			tag, ok := parseCatalogFilename(name)
			if !ok {
				continue
			}
			c.files[tag] = append(c.files[tag], catalogFile{fsys: fsys, name: name})
			if !slices.Contains(c.tags, tag) {
				c.tags = append(c.tags, tag)
			}
		}
	}
	return c, nil
}

// bundleFor returns an immutable bundle for tag, loading it once if needed.
// An unreadable or unsupported translation falls back to English.
func (c *Catalogs) bundleFor(tag language.Tag) (*goi18n.Bundle, language.Tag) {
	if tag == language.English {
		return c.enBundle, language.English
	}
	c.mu.RLock()
	if c.loaded[tag] {
		b := c.bundles[tag]
		c.mu.RUnlock()
		if b == nil {
			return c.enBundle, language.English
		}
		return b, tag
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded[tag] {
		if b := c.bundles[tag]; b != nil {
			return b, tag
		}
		return c.enBundle, language.English
	}
	b := c.buildBundle(tag)
	c.bundles[tag] = b
	c.loaded[tag] = true
	if b == nil {
		return c.enBundle, language.English
	}
	return b, tag
}

// buildBundle constructs a dedicated bundle holding en and tag. Callers must
// hold c.mu.
func (c *Catalogs) buildBundle(tag language.Tag) *goi18n.Bundle {
	b := goi18n.NewBundle(language.English)
	if err := b.AddMessages(language.English, c.enMsgs...); err != nil {
		return nil
	}
	if tag == Pseudo {
		msgs := make([]*goi18n.Message, len(c.enMsgs))
		for i, m := range c.enMsgs {
			msgs[i] = pseudoMessage(m)
		}
		if err := b.AddMessages(Pseudo, msgs...); err != nil {
			return nil
		}
		return b
	}
	unmarshalers := map[string]goi18n.UnmarshalFunc{"toml": toml.Unmarshal}
	loadedAny := false
	for _, src := range c.files[tag] {
		data, err := fs.ReadFile(src.fsys, src.name)
		if err != nil {
			continue
		}
		f, err := goi18n.ParseMessageFileBytes(data, src.name, unmarshalers)
		if err != nil || f.Tag == Pseudo {
			continue
		}
		valid := slices.DeleteFunc(f.Messages, func(m *goi18n.Message) bool { return checkMessage(m) != nil })
		if err := b.AddMessages(tag, valid...); err != nil {
			continue
		}
		for _, m := range valid {
			if m.One != "" {
				c.plural[m.ID] = true
			}
		}
		loadedAny = true
	}
	if !loadedAny {
		return nil
	}
	return b
}

func (c *Catalogs) isPlural(id string) bool {
	c.mu.RLock()
	ok := c.plural[id]
	c.mu.RUnlock()
	return ok
}

// Has reports whether the en catalog holds an ID.
func (c *Catalogs) Has(id string) bool { return c.en[id] }

// Printer returns a printer of these catalogs for a language setting.
func (c *Catalogs) Printer(setting string) *Printer {
	b, tag := c.bundleFor(c.Match(setting))
	p := newPrinter(b, tag)
	p.isPlural = c.isPlural
	return p
}

// Printer returns catalog text and formats values in one language.
type Printer struct {
	localizer *goi18n.Localizer
	numbers   *message.Printer
	// plain writes a number in the digits that numbers shows, in English
	// and without grouping, for the plural rules.
	plain    *message.Printer
	isPlural func(string) bool
}

func newPrinter(b *goi18n.Bundle, tag language.Tag) *Printer {
	return &Printer{
		localizer: goi18n.NewLocalizer(b, tag.String()),
		numbers:   message.NewPrinter(tag),
		plain:     message.NewPrinter(language.English),
	}
}

// T returns the catalog message for id, with data filling its template. A
// message that the active catalog lacks falls back to en, and a message that
// en lacks too returns the id itself, so a scenario shows it.
func (p *Printer) T(id string, data ...map[string]any) string {
	if PluralGuard && p.isPlural != nil && p.isPlural(id) {
		panic(fmt.Sprintf("i18n: %s has plural forms, which Printer.T cannot choose: use Printer.N, Size, or Duration", id))
	}
	cfg := &goi18n.LocalizeConfig{MessageID: id}
	if len(data) > 0 {
		cfg.TemplateData = data[0]
	}
	return p.localize(cfg)
}

// N returns the plural form of the message id that fits count, with data
// filling its template. Count in the template is always count, formatted.
func (p *Printer) N(id string, count int, data ...map[string]any) string {
	fill := map[string]any{}
	if len(data) > 0 {
		maps.Copy(fill, data[0])
	}
	fill["Count"] = p.Number(float64(count), 0)
	return p.localize(&goi18n.LocalizeConfig{MessageID: id, PluralCount: count, TemplateData: fill})
}

func (p *Printer) localize(cfg *goi18n.LocalizeConfig) string {
	// Localize reports a message missing from the active catalog even when it
	// returns the en text, so only an empty text means that both lack it.
	text, _ := p.localizer.Localize(cfg)
	if text == "" {
		return cfg.MessageID
	}
	return text
}

// checkMessage requires the other form, which the printer uses for every
// message without a count, and parses each form as the printer will. That way
// a broken entry fails when the catalog loads, not as an ID in help.
func checkMessage(m *goi18n.Message) error {
	if m.Other == "" {
		return fmt.Errorf("%s has no other form", m.ID)
	}
	left := cmp.Or(m.LeftDelim, "{{")
	for _, form := range []string{m.Zero, m.One, m.Two, m.Few, m.Many, m.Other} {
		if !strings.Contains(form, left) {
			continue
		}
		if _, err := (&template.TextParser{}).Parse(form, m.LeftDelim, m.RightDelim); err != nil {
			return fmt.Errorf("%s: %w", m.ID, err)
		}
	}
	return nil
}
