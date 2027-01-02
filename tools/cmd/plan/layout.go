package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// D089 retires the explanation folder, including its decision files.
const formerDocs = "docs/explanation"

// redirectPages keep an old address that a released text links to.
var redirectPages = []string{
	"docs/installation.md",
}

// checkLayout requires the project pages and refuses pages at the root of docs/ or in formerDocs, other
// than the index and redirectPages.
func checkLayout(root string) ([]string, error) {
	if !fileExists(root, userDocsMap) {
		return nil, nil
	}
	pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(formerDocs)), func(p string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err == nil && !d.IsDir() {
			pages = append(pages, p)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, rel := range []string{"docs/north-star/1-business-case.md", "docs/north-star/2-vision.md", "docs/north-star/3-principles.md", decisionDir + "/INDEX.md"} {
		if info, err := os.Stat(filepath.Join(root, rel)); err != nil || !info.Mode().IsRegular() {
			problems = append(problems, rel+": missing project page")
		}
	}
	for _, p := range pages {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		if rel != userDocsMap && !slices.Contains(redirectPages, rel) {
			problems = append(problems, fmt.Sprintf("%s: move the page to the folder of its type, as %s#place-a-page says", rel, userDocsMap))
		}
	}
	return problems, nil
}
