package client

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The jobs of this file need a part of gdal that some systems ship as a package of its own.

// validate runs a check whose exit 1 can mean "not valid". It gives the text of the check.
func (s *session) validate(args ...string) (string, error) {
	ended, err := s.exec(s.program(args))
	switch rep := read(ended.Stderr); {
	case err != nil:
		return "", err
	case bytes.Contains(ended.Stderr, []byte("No module named 'osgeo_utils'")):
		return "", &PackageError{"python-gdal"}
	case len(rep.errors) > 0:
		return "", s.failed(ended.Exit, ended.Stderr)
	default:
		s.note(rep)
	}
	return string(ended.Stdout), nil
}

// verdict gives the problems and the notes of a check.
func verdict(valid bool, problems, notes []string) Facts {
	return Facts{"valid": valid, "problem_count": len(problems), "problems": problems, "note_count": len(notes), "notes": notes}
}

func validateCOG(s *session, r Request, _ []string) (Facts, error) {
	text, err := s.validate("driver", "cog", "validate", "--full-check=yes", "--dataset="+local(r.Args[0]))
	if err != nil {
		return nil, err
	}
	valid := strings.Contains(text, "is a valid cloud optimized GeoTIFF")
	if !valid && !strings.Contains(text, "is NOT a valid cloud optimized GeoTIFF") {
		return nil, drift("cog validate")
	}
	problems, notes := []string{}, []string{}
	list := &notes
	for line := range strings.Lines(text) {
		if strings.Contains(line, "following errors were found") {
			list = &problems
		}
		if item, ok := strings.CutPrefix(line, " - "); ok {
			*list = append(*list, strings.TrimSpace(item))
		}
	}
	// The check of gdal reads the headers only, so a cut file would pass (sources/gdal-errors.txt).
	if _, err := s.raster(local(r.Args[0]), false); err != nil {
		return nil, err
	}
	return verdict(valid, problems, notes), nil
}

var requirement = regexp.MustCompile(`(?m)^Req \d+: .*$`)

func validateGPKG(s *session, r Request, _ []string) (Facts, error) {
	text, err := s.validate("driver", "gpkg", "validate", "--full-check", "--dataset="+local(r.Args[0]))
	if err != nil {
		return nil, err
	}
	problems := append([]string{}, requirement.FindAllString(text, -1)...)
	if valid := strings.Contains(text, "Validation succeeded"); valid != (len(problems) == 0) {
		return nil, drift("gpkg validate")
	}
	return verdict(len(problems) == 0, problems, []string{}), nil
}

// optional checks that gdal has a command. Without the library of its driver, gdal shows the help of the group above it.
func (s *session) optional(packages string, words ...string) error {
	ended, err := s.exec(s.program(append(append([]string{"driver"}, words...), "--help")))
	if err == nil && !strings.Contains(string(ended.Stdout), "gdal driver "+strings.Join(words, " ")+" ") {
		return &PackageError{packages}
	}
	return err
}

func layersPDF(s *session, r Request, _ []string) (Facts, error) {
	if err := s.optional("poppler and podofo", "pdf", "list-layers"); err != nil {
		return nil, err
	}
	raw, err := s.gdal("driver", "pdf", "list-layers", "--output-format=json", "--input="+local(r.Args[0]))
	if err != nil {
		return nil, err
	}
	names := []string{}
	if json.Unmarshal(raw, &names) != nil {
		return nil, drift("pdf list-layers")
	}
	return Facts{"layer_count": len(names), "layer_names": names}, nil
}

// besideParts keeps _metadata above its parts, because the index names them from its own folder.
func besideParts(_ Request, t *task) error {
	dir, name := filepath.Split(t.output)
	if name != "_metadata" {
		return invalid("parts", "the output must have the name _metadata")
	}
	root, err := filepath.EvalSymlinks(dir + ".")
	if err != nil {
		return invalid("output", "%s", err)
	}
	seen := map[string]bool{}
	for _, path := range t.inputs {
		folder, base := filepath.Split(path)
		real, err := filepath.EvalSymlinks(folder + ".")
		if err != nil {
			return invalid("input", "%s", err)
		}
		if root, err = filepath.Abs(root); err == nil {
			real, err = filepath.Abs(real)
		}
		if err != nil {
			return err
		}
		part, err := filepath.Rel(root, filepath.Join(real, base))
		if err != nil || !filepath.IsLocal(part) || seen[part] {
			return invalid("parts", "%q is not once in the folder of the output, or below it", path)
		}
		seen[part] = true
		t.parts = append(t.parts, [2]string{part, filepath.Join(real, base)})
	}
	return nil
}

// indexParts builds the index in a private folder with links to the parts, then reads the whole set through it.
func indexParts(s *session, t *task) error {
	if err := s.optional("arrow", "parquet", "create-metadata-file"); err != nil {
		return err
	}
	set, want := filepath.Join(s.dir, "set"), 0
	args := []string{"driver", "parquet", "create-metadata-file"}
	for _, p := range t.parts {
		link := filepath.Join(set, p[0])
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(p[1], link); err != nil {
			return err
		}
		part, err := s.vector(link, false)
		if err != nil {
			return err
		}
		want += count(part["features"])
		args = append(args, "--input="+link)
	}
	index := filepath.Join(set, "_metadata")
	if _, err := s.gdal(append(args, "--output="+index)...); err != nil {
		return err
	}
	whole, err := s.vector(set, false)
	if err != nil {
		return err
	}
	if whole["features"] != want {
		return drift("the index does not give every feature of its parts")
	}
	t.facts = Facts{"indexed_files": len(t.parts), "features": want}
	// stagedreplace: The index moves within the private workspace before verification.
	return os.Rename(index, t.result)
}
