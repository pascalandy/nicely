package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"go.yaml.in/yaml/v3"
)

type Conversion struct{ Input, Output, Format string }

func (j Conversion) Convert(ctx context.Context, c Client, dry bool) (int64, error) {
	from := strings.TrimPrefix(strings.ToLower(filepath.Ext(j.Input)), ".")
	if !slices.Contains([]string{"docx", "pptx", "xlsx", "html", "epub", "csv"}, from) || strings.Contains(j.Input, "://") || platform.CheckRegularInput(j.Input) != nil {
		return 0, ErrInput
	}
	if !slices.Contains([]string{"md", "json", "yaml", "html", "text", "doctags", "latex"}, j.Format) || j.Output == "-" || platform.CheckDistinctPaths(j.Input, j.Output) != nil {
		return 0, ErrUsage
	}
	out := platform.FileOutput{Path: j.Output}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return 0, err
		}
		return 0, ErrUsage
	}
	if dry {
		return 0, nil
	}
	size, err := out.Publish(func(path string) error {
		_, err := c.run(ctx, "convert", "--fail-on", "partial", "--from", from, "--to", j.Format, "--html-image-fetch", "none", "--image-export-mode", "placeholder", "--no-enable-remote-services", "--no-allow-external-plugins", "--output-file", path, "--", platform.FileArg(j.Input))
		return err
	}, j.verify)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return 0, ErrRun
	}
	return size, err
}

func (j Conversion) verify(r io.Reader) error {
	b, err := io.ReadAll(r)
	b = bytes.TrimSpace(b)
	if err != nil || len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return ErrRun
	}
	switch j.Format {
	case "json", "yaml":
		var doc struct {
			Schema  string         `json:"schema_name" yaml:"schema_name"`
			Body    map[string]any `json:"body" yaml:"body"`
			Version string         `json:"version" yaml:"version"`
		}
		if j.Format == "json" {
			err = json.Unmarshal(b, &doc)
		} else {
			dec := yaml.NewDecoder(bytes.NewReader(b))
			err = dec.Decode(&doc)
			if !errors.Is(dec.Decode(new(any)), io.EOF) {
				return ErrRun
			}
		}
		if err != nil || doc.Schema != "DoclingDocument" || doc.Body == nil || doc.Version == "" {
			return ErrRun
		}
	case "html", "doctags", "latex":
		bounds := map[string][2]string{"html": {"<!DOCTYPE html>", "</html>"}, "doctags": {"<doctag>", "</doctag>"}, "latex": {`\documentclass`, `\end{document}`}}[j.Format]
		if !bytes.HasPrefix(b, []byte(bounds[0])) || !bytes.HasSuffix(b, []byte(bounds[1])) {
			return ErrRun
		}
	}
	return nil
}
