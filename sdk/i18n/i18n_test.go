package i18n

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

func sdkCatalogs(t *testing.T) *Catalogs {
	t.Helper()
	c, err := Load(Locales())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMatch(t *testing.T) {
	cases := map[string]string{
		"en":          "en",
		"en-US":       "en",
		"en_US.UTF-8": "en",
		"en-GB":       "en",
		"en-XA":       "en-XA",
		"en_XA.UTF-8": "en-XA",
		"fr_CA.UTF-8": "fr-CA",
		"xx":          "en",
		"C":           "en",
		"C.UTF-8":     "en",
		"POSIX":       "en",
		"":            "en",
	}
	for setting, want := range cases {
		if got := sdkCatalogs(t).Match(setting).String(); got != want {
			t.Errorf("Match(%q) = %s, want %s", setting, got, want)
		}
	}
}

type recordingFS struct {
	base   fs.FS
	mu     sync.Mutex
	reads  []string
	denied map[string]error
}

func (r *recordingFS) Open(name string) (fs.File, error) {
	if err := r.denied[name]; err != nil {
		r.record(name)
		return nil, err
	}
	if name != "." {
		r.record(name)
	}
	return r.base.Open(name)
}

func (r *recordingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(r.base, name)
}

func (r *recordingFS) record(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads = append(r.reads, name)
}

func (r *recordingFS) readFiles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.reads)
}

// TestLoadReadsOnlyActiveLanguage proves that Load reads en.toml only, and
// each Printer reads only the language it needs, once.
func TestLoadReadsOnlyActiveLanguage(t *testing.T) {
	rec := &recordingFS{
		base: fstest.MapFS{
			"en.toml":    {Data: []byte("[\"hi\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
			"fr-CA.toml": {Data: []byte("[\"hi\"]\nother = \"Bonjour\"\n")},
			"de.toml":    {Data: []byte("[\"hi\"]\nother = \"Hallo\"\n")},
			"ja.toml":    {Data: []byte("[\"hi\"]\nother = \"こんにちは\"\n")},
			"en-XA.toml": {Data: []byte("[\"hi\"]\nother = \"Never shown\"\n")},
		},
	}
	c, err := Load(rec)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.readFiles(); !slices.Equal(got, []string{"en.toml"}) {
		t.Fatalf("Load read %v, want only [en.toml]", got)
	}
	if got := c.Printer("en").T("hi"); got != "Hello" {
		t.Fatalf("en: got %q, want Hello", got)
	}
	if got := rec.readFiles(); !slices.Equal(got, []string{"en.toml"}) {
		t.Fatalf("Printer(en) read %v, want only [en.toml]", got)
	}
	if got := c.Printer("fr-CA").T("hi"); got != "Bonjour" {
		t.Fatalf("fr-CA: got %q, want Bonjour", got)
	}
	if got := c.Printer("fr-FR").T("hi"); got != "Bonjour" {
		t.Fatalf("fr-FR: got %q, want Bonjour", got)
	}
	if got := rec.readFiles(); !slices.Equal(got, []string{"en.toml", "fr-CA.toml"}) {
		t.Fatalf("after fr-CA and fr-FR: read %v, want [en.toml fr-CA.toml]", got)
	}
	if got := c.Printer("en-XA").T("hi"); !strings.HasPrefix(got, "⟦") || strings.Contains(got, "Never shown") {
		t.Fatalf("en-XA: got %q, want pseudo text", got)
	}
	if got := rec.readFiles(); !slices.Equal(got, []string{"en.toml", "fr-CA.toml"}) {
		t.Fatalf("en-XA read extra files: %v", got)
	}
	for _, unused := range []string{"de.toml", "ja.toml", "en-XA.toml"} {
		if slices.Contains(rec.readFiles(), unused) {
			t.Errorf("unused catalog %s was read", unused)
		}
	}
}

// TestUnreadableTranslationFallsBackToEnglish proves that a translation that
// cannot be read or parsed is skipped and falls back to en.
func TestUnreadableTranslationFallsBackToEnglish(t *testing.T) {
	rec := &recordingFS{
		base: fstest.MapFS{
			"en.toml":    {Data: []byte("[\"hi\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
			"fr-CA.toml": {Data: []byte("[\"hi\"]\nother = \"Bonjour\"\n")},
			"de.toml":    {Data: []byte("not valid toml [[[")},
		},
		denied: map[string]error{"fr-CA.toml": fs.ErrPermission},
	}
	c, err := Load(rec)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Printer("fr-CA").T("hi"); got != "Hello" {
		t.Errorf("unreadable fr-CA: got %q, want Hello", got)
	}
	if got := c.Printer("de").T("hi"); got != "Hello" {
		t.Errorf("invalid de: got %q, want Hello", got)
	}
	if !c.Has("hi") || c.Has("missing") {
		t.Errorf("Has broken after fallback")
	}
}

// TestCatalogsConcurrentUse exercises lazy loading and lookup from many
// goroutines under the race detector.
func TestCatalogsConcurrentUse(t *testing.T) {
	rec := &recordingFS{
		base: fstest.MapFS{
			"en.toml":    {Data: []byte("[\"hi\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
			"fr-CA.toml": {Data: []byte("[\"hi\"]\nother = \"Bonjour\"\n")},
			"de.toml":    {Data: []byte("[\"hi\"]\nother = \"Hallo\"\n")},
			"ja.toml":    {Data: []byte("[\"hi\"]\nother = \"こんにちは\"\n")},
			"es.toml":    {Data: []byte("broken [[[")},
		},
	}
	c, err := Load(rec)
	if err != nil {
		t.Fatal(err)
	}
	langs := []struct{ setting, want string }{
		{"en", "Hello"},
		{"fr-CA", "Bonjour"},
		{"de", "Hallo"},
		{"ja", "こんにちは"},
		{"es", "Hello"},
		{"en-XA", "⟦"},
	}
	var wg sync.WaitGroup
	for range 8 {
		for _, tc := range langs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = c.Has("hi")
				_ = c.Match(tc.setting)
				got := c.Printer(tc.setting).T("hi")
				if tc.setting == "en-XA" {
					if !strings.HasPrefix(got, "⟦") {
						t.Errorf("en-XA: got %q", got)
					}
				} else if got != tc.want {
					t.Errorf("%s: got %q, want %q", tc.setting, got, tc.want)
				}
			}()
		}
	}
	wg.Wait()
}

func TestPluralForms(t *testing.T) {
	b := goi18n.NewBundle(language.English)
	files := &goi18n.Message{ID: "files", One: "{{.Count}} file", Other: "{{.Count}} files"}
	fichiers := &goi18n.Message{ID: "files", One: "{{.Count}} fichier", Other: "{{.Count}} fichiers"}
	if err := b.AddMessages(language.English, files); err != nil {
		t.Fatal(err)
	}
	if err := b.AddMessages(language.MustParse("fr-CA"), fichiers); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		lang  string
		count int
		want  string
	}{
		{"en", 0, "0 files"},
		{"en", 1, "1 file"},
		{"en", 2, "2 files"},
		{"en", 1500, "1,500 files"},
		{"fr-CA", 0, "0 fichier"},
		{"fr-CA", 1, "1 fichier"},
		{"fr-CA", 2, "2 fichiers"},
		{"fr-CA", 1500, "1 500 fichiers"},
	}
	for _, c := range cases {
		got := newPrinter(b, language.MustParse(c.lang)).N("files", c.count)
		if got := strings.ReplaceAll(got, "\u00a0", " "); got != c.want {
			t.Errorf("%s, %d: got %q, want %q", c.lang, c.count, got, c.want)
		}
	}
	if got := newPrinter(b, language.English).N("files", 1, map[string]any{"Count": "2"}); got != "1 file" {
		t.Errorf("a Count in data changed the count: got %q, want %q", got, "1 file")
	}
}

// TestPluralGuard proves the guard that the test binary of cmd/ncly turns
// on. T refuses a message with a one form in any loaded language and names
// its ID, and N still renders it. Off, as in a release, T renders the other
// form. go-i18n rejects tlh, which has no plural rule, so its forms count for
// nothing.
func TestPluralGuard(t *testing.T) {
	c, err := Load(fstest.MapFS{
		"en.toml": {Data: []byte(`
[files]
description = "d"
one = "{{.Count}} file"
other = "{{.Count}} files"

[ready]
description = "d"
other = "Download ready"

[hello]
description = "d"
other = "Hello"
`)},
		"fr-CA.toml": {Data: []byte(`
[ready]
description = "d"
one = "{{.Count}} fichier prêt"
other = "{{.Count}} fichiers prêts"
`)},
		"tlh.toml": {Data: []byte(`
[hello]
description = "d"
one = "nuqneH"
other = "nuqneH"
`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	en, fr := c.Printer("en"), c.Printer("fr-CA")
	_ = c.Printer("tlh")
	if got := en.T("files", map[string]any{"Count": "1"}); got != "1 files" {
		t.Errorf("guard off: got %q, want %q", got, "1 files")
	}
	PluralGuard = true
	t.Cleanup(func() { PluralGuard = false })
	if got := en.T("hello"); got != "Hello" {
		t.Errorf("a message without a one form: got %q, want %q", got, "Hello")
	}
	if got := en.N("files", 1); got != "1 file" {
		t.Errorf("N: got %q, want %q", got, "1 file")
	}
	// ready has a one form in fr-CA only, so T refuses it in en too.
	for _, call := range []struct {
		lang string
		p    *Printer
		id   string
	}{{"en", en, "files"}, {"en", en, "ready"}, {"fr-CA", fr, "ready"}} {
		func() {
			defer func() {
				if r := recover(); !strings.Contains(fmt.Sprint(r), call.id+" has plural forms") {
					t.Errorf("%s, %s: got panic %v, want one that names %s", call.lang, call.id, r, call.id)
				}
			}()
			call.p.T(call.id, map[string]any{"Count": "1"})
		}()
	}
}
