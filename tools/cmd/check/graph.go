package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type module struct {
	dir      string
	patterns []string
}

// These are the module contexts covered by the exhaustive recipes in justfile.
func modules() []module {
	return []module{
		{".", []string{"./...", "./testdata/providers/..."}},
		{"tools", []string{"./cmd/..."}},
		{"testdata/providers/standalone", []string{"./..."}},
		{"testdata/providers/standalone-named", []string{"./..."}},
	}
}

type metadata struct {
	Dir, ImportPath, ForTest                     string
	Imports, TestImports, XTestImports           []string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles  []string
	IgnoredGoFiles                               []string
	Error                                        *struct{ Err string }
}

type pkg struct {
	dir, name, module string
	imports           []string
	files             []string
	// embeds are the files that the package compiles in, and ignored its Go files for other systems.
	embeds, ignored []string
}

func checkModules(ctx context.Context, root string) error {
	index, err := git(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	for _, entry := range strings.Split(string(index), "\x00") {
		if strings.HasPrefix(entry, "160000 ") {
			return fmt.Errorf("submodule lacks full-tier coverage")
		}
	}
	data, err := git(ctx, root, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	covered := map[string]bool{}
	for _, m := range modules() {
		covered[filepath.ToSlash(filepath.Join(m.dir, "go.mod"))] = true
	}
	for _, name := range strings.Split(string(data), "\x00") {
		if name == "" || filepath.Base(name) != "go.mod" {
			continue
		}
		if _, err := os.Lstat(repositoryPath(root, name)); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if !covered[name] {
			return fmt.Errorf("module %q lacks full-tier coverage", name)
		}
	}
	for name := range covered {
		info, err := os.Lstat(repositoryPath(root, name))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("covered module %q missing or irregular", name)
		}
	}
	return nil
}

func packages(ctx context.Context, root string) ([]pkg, error) {
	type result struct {
		data []byte
		err  error
	}
	moduleList := modules()
	results := make([]result, len(moduleList))
	var wg sync.WaitGroup
	for i, m := range moduleList {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dir := repositoryPath(root, m.dir)
			args := append([]string{
				"go", "list", "-deps", "-test",
				"-json=Dir,ImportPath,ForTest,Imports,TestImports,XTestImports,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles,IgnoredGoFiles,Error",
			}, m.patterns...)
			data, err := output(ctx, dir, args...)
			results[i] = result{data, err}
		}()
	}
	wg.Wait()
	var all []pkg
	for i, m := range moduleList {
		if results[i].err != nil {
			return nil, results[i].err
		}
		dir := repositoryPath(root, m.dir)
		decoder := json.NewDecoder(bytes.NewReader(results[i].data))
		for {
			var p metadata
			if err := decoder.Decode(&p); err == io.EOF {
				break
			} else if err != nil {
				return nil, fmt.Errorf("go list metadata: %w", err)
			}
			if p.Error != nil {
				return nil, fmt.Errorf("go list reported a package error in %q", p.ImportPath)
			}
			if p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test") {
				continue
			}
			rel, err := filepath.Rel(dir, p.Dir)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				continue
			}
			// Local replacements appear as dependencies in several contexts. Keep their owning module's copy.
			owner := "."
			for _, candidate := range modules()[1:] {
				base := repositoryPath(root, candidate.dir)
				if p.Dir == base || strings.HasPrefix(p.Dir, base+string(filepath.Separator)) {
					owner = candidate.dir
				}
			}
			if owner != m.dir {
				continue
			}
			if m.dir == "tools" && !strings.HasPrefix(rel, "cmd"+string(filepath.Separator)) {
				return nil, fmt.Errorf("tools package %q lacks full-tier test coverage", rel)
			}
			imports := append(slices.Clone(p.Imports), p.TestImports...)
			imports = append(imports, p.XTestImports...)
			files := append(slices.Clone(p.GoFiles), p.CgoFiles...)
			files = append(files, p.TestGoFiles...)
			files = append(files, p.XTestGoFiles...)
			embeds := slices.Concat(p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles)
			all = append(all, pkg{p.Dir, p.ImportPath, m.dir, imports, files, embeds, p.IgnoredGoFiles})
		}
	}
	return all, nil
}
