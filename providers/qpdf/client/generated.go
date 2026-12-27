package client

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// generatedSet keeps numbered pages or external streams private until the entire result is ready.
type generatedSet struct {
	dir, output, input string
	noOverwrite        bool
	before             *platform.OutputListing
	files              []platform.StagedFile
}

func newGeneratedSet(input, output string, noOverwrite bool) (*generatedSet, error) {
	dir, _ := filepath.Split(output)
	if dir == "" {
		dir = "."
	}
	before, err := platform.OutputEntries(dir)
	if err != nil {
		return nil, err
	}
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(physical)
	if err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(abs, ".ncly-qpdf-set-")
	if err != nil {
		return nil, err
	}
	return &generatedSet{input: input, noOverwrite: noOverwrite, dir: stage, output: output, before: before}, nil
}

func (s *generatedSet) add(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil || !info.Mode().IsRegular() {
		return malformed("generated file")
	}
	was := s.before.Find(filepath.Base(to))
	if err := ValidateDistinctPaths(s.input, to, "output"); err != nil {
		return err
	}
	if was != nil && s.noOverwrite {
		return platform.ErrOutputChanged
	}
	if err := platform.PreserveGeneratedMode(from, to, was); err != nil {
		return err
	}
	s.files = append(s.files, platform.StagedFile{Stage: from, Path: to, Before: was, ReplaceLink: true})
	return nil
}

func (s *generatedSet) publishPages(ctx context.Context, text, template string) ([]string, error) {
	staged, err := splitFiles(text, template)
	if err != nil {
		return nil, err
	}
	prefix, suffix := splitTemplate(s.output)
	var outputs []string
	for _, from := range staged {
		page := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(from), "page-"), ".pdf")
		to := prefix + page + suffix
		if err := s.add(filepath.Join(s.dir, filepath.Base(from)), to); err != nil {
			return nil, err
		}
		outputs = append(outputs, to)
	}
	if err := platform.PublishStaged(ctx, s.files...); err != nil {
		return nil, err
	}
	return outputs, nil
}

// QPDF writes the paths used by the tool into stream.datafile. Translate only those
// references and preserve the exact representation of numbers in the source document.
func (s *generatedSet) streams(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if !json.Valid(data) || dec.Decode(&doc) != nil || doc == nil {
		return malformed("JSON output")
	}
	if err := s.translate(doc); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	if len(entries) != len(s.files) {
		return malformed("unreferenced streams")
	}
	if len(entries) == 0 {
		return nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o600)
}

func (s *generatedSet) translate(value any) error {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if err := s.translate(item); err != nil {
				return err
			}
		}
	case map[string]any:
		if stream, ok := v["stream"].(map[string]any); ok {
			if from, ok := stream["datafile"].(string); ok {
				number, ok := strings.CutPrefix(from, filepath.Join(s.dir, "stream-"))
				n, err := strconv.Atoi(number)
				if !ok || err != nil || n < 1 || strconv.Itoa(n) != number {
					return malformed("stream path")
				}
				to := s.output + "-" + number
				if err := s.add(from, to); err != nil {
					return err
				}
				stream["datafile"] = to
			}
		}
		for _, item := range v {
			if err := s.translate(item); err != nil {
				return err
			}
		}
	}
	return nil
}
