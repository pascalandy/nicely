package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/pascalandy/nicely/sdk/i18n"
	"golang.org/x/text/language"
)

var entryKeyOrder = []string{
	"hash",
	"description",
	"leftdelim",
	"rightdelim",
	"zero",
	"one",
	"two",
	"few",
	"many",
	"other",
}

func validateTargetLang(lang string) (language.Tag, error) {
	tag, ok := i18n.ParseCanonicalTag(lang)
	if !ok || tag == language.English {
		return language.Und, fmt.Errorf("%q is not a valid canonical non-English language tag", lang)
	}
	return tag, nil
}

func runRelease(root string, stdout, stderr io.Writer) int {
	owners, err := discoverOwners(root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	var total int
	for _, o := range owners {
		findings := i18n.CheckRelease(os.DirFS(o.dir), o.domain)
		for _, f := range findings {
			_, _ = fmt.Fprintf(stderr, "%s/%s\n", o.relDir, f)
			total++
		}
	}
	if total > 0 {
		_, _ = fmt.Fprintf(stderr, "catalogs release: %d findings across %d owners\n", total, len(owners))
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "catalogs release: ok (%d owners, %d translations)\n", len(owners), len(i18n.ReleasedTranslations()))
	return 0
}

func runTodo(root, lang string, ownerNames []string, stdout, stderr io.Writer) int {
	tag, err := validateTargetLang(lang)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	all, err := discoverOwners(root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	selected, err := selectOwners(all, ownerNames)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	spec := i18n.PluralForms(tag)
	var b strings.Builder
	first := true
	for _, o := range selected {
		enOrder, enEntries, err := readOrderedCatalog(filepath.Join(o.dir, "en.toml"))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		trEntries := map[string]map[string]any{}
		trPath := filepath.Join(o.dir, lang+".toml")
		if _, existing, err := readOrderedCatalog(trPath); err == nil {
			trEntries = existing
		} else if !errors.Is(err, os.ErrNotExist) {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		for _, id := range enOrder {
			enEntry := enEntries[id]
			enForms := entryForms(enEntry)
			wantHash := i18n.Hash(enForms)
			status := ""
			if tr, ok := trEntries[id]; !ok {
				status = "missing"
			} else if gotHash, _ := tr["hash"].(string); gotHash != wantHash {
				status = "stale"
			} else {
				continue
			}
			required := []string{"other"}
			var optional []string
			if strings.TrimSpace(enForms.One) != "" {
				required = spec.Required
				optional = spec.Optional
			}
			if !first {
				b.WriteByte('\n')
			}
			first = false
			writeTodoEntry(&b, id, o.name, status, enEntry, required, optional)
		}
	}
	_, _ = io.WriteString(stdout, b.String())
	return 0
}

func writeTodoEntry(b *strings.Builder, id, ownerName, status string, enEntry map[string]any, required, optional []string) {
	desc, _ := enEntry["description"].(string)
	_, _ = fmt.Fprintf(b, "[%s]\n", tomlQuote(id))
	_, _ = fmt.Fprintf(b, "owner = %s\n", tomlQuote(ownerName))
	_, _ = fmt.Fprintf(b, "status = %s\n", tomlQuote(status))
	_, _ = fmt.Fprintf(b, "description = %s\n", tomlQuote(desc))
	_, _ = fmt.Fprintf(b, "forms = %s\n", tomlStringArray(required))
	if len(optional) > 0 {
		_, _ = fmt.Fprintf(b, "optional_forms = %s\n", tomlStringArray(optional))
	}
	_, _ = fmt.Fprintf(b, "[%s.en]\n", tomlQuote(id))
	for _, form := range []string{"zero", "one", "two", "few", "many", "other"} {
		if v, _ := enEntry[form].(string); v != "" {
			_, _ = fmt.Fprintf(b, "%s = %s\n", form, tomlQuote(v))
		}
	}
}

func tomlStringArray(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = tomlQuote(item)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func runApply(root, cwd, lang, ownerName, file string, stdout, stderr io.Writer) int {
	if _, err := validateTargetLang(lang); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	all, err := discoverOwners(root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	selected, err := selectOwners(all, []string{ownerName})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	o := selected[0]
	inputPath := file
	if !filepath.IsAbs(inputPath) {
		inputPath = filepath.Join(cwd, inputPath)
	}
	enPath := filepath.Join(o.dir, "en.toml")
	enBytes, err := os.ReadFile(enPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	enOrder, enEntries, err := readOrderedCatalog(enPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	enSet := make(map[string]bool, len(enOrder))
	enHashes := make(map[string]string, len(enOrder))
	for _, id := range enOrder {
		enSet[id] = true
		enHashes[id] = i18n.Hash(entryForms(enEntries[id]))
	}
	trPath := filepath.Join(o.dir, lang+".toml")
	merged := map[string]map[string]any{}
	if _, existing, err := readOrderedCatalog(trPath); err == nil {
		for id, entry := range existing {
			if enSet[id] {
				merged[id] = maps.Clone(entry)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, incoming, err := readOrderedCatalog(inputPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	for id, entry := range incoming {
		copyEntry := maps.Clone(entry)
		if enSet[id] {
			copyEntry["hash"] = enHashes[id]
		}
		merged[id] = copyEntry
	}
	rendered, err := formatCatalog(enOrder, merged)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	memFS := fstest.MapFS{
		"en.toml":      {Data: enBytes},
		lang + ".toml": {Data: []byte(rendered)},
	}
	if err := i18n.CheckCatalogs(memFS, o.domain); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeAtomic(trPath, []byte(rendered)); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "updated %s/%s.toml (%d entries)\n", o.relDir, lang, len(merged))
	return 0
}

func formatCatalog(enOrder []string, entries map[string]map[string]any) (string, error) {
	var order []string
	seen := map[string]bool{}
	for _, id := range enOrder {
		if _, ok := entries[id]; ok {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		if !seen[id] {
			order = append(order, id)
		}
	}
	var b strings.Builder
	for i, id := range order {
		if i > 0 {
			b.WriteByte('\n')
		}
		_, _ = fmt.Fprintf(&b, "[%s]\n", tomlQuote(id))
		entry := entries[id]
		emitted := map[string]bool{}
		for _, key := range entryKeyOrder {
			val, ok := entry[key]
			if !ok {
				continue
			}
			emitted[key] = true
			if err := writeCatalogField(&b, id, key, val); err != nil {
				return "", err
			}
		}
		for _, key := range slices.Sorted(maps.Keys(entry)) {
			if emitted[key] {
				continue
			}
			if err := writeCatalogField(&b, id, key, entry[key]); err != nil {
				return "", err
			}
		}
	}
	return b.String(), nil
}

func writeCatalogField(b *strings.Builder, id, key string, val any) error {
	s, ok := val.(string)
	if !ok {
		return fmt.Errorf("%s: key %q must be a string, got %T", id, key, val)
	}
	_, _ = fmt.Fprintf(b, "%s = %s\n", key, tomlQuote(s))
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".catalog-*.toml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func runExceptions(root string, stdout, stderr io.Writer) int {
	owners, err := discoverOwners(root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	for _, o := range owners {
		list, err := i18n.FindEnglishExceptions(os.DirFS(o.dir))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		for _, ex := range list {
			_, _ = fmt.Fprintf(stdout, "%s/%s %s: %s\n", o.relDir, ex.File, ex.ID, ex.Reason)
		}
	}
	return 0
}
