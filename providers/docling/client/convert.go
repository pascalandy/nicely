package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
	"go.yaml.in/yaml/v3"
)

type Conversion struct {
	Input, Output, Format, Chunks, Fetch, Pipeline, Cache, Artifacts string
	Classify, OCR, Tables                                            bool
}

func (j Conversion) Convert(ctx context.Context, c Client, dry bool) (int64, error) {
	from := strings.TrimPrefix(strings.ToLower(filepath.Ext(j.Input)), ".")
	if !slices.Contains([]string{"docx", "pptx", "xlsx", "html", "epub", "csv", "pdf", "png"}, from) || strings.Contains(j.Input, "://") || platform.CheckRegularInput(j.Input) != nil {
		return 0, ErrInput
	}
	if !slices.Contains([]string{"md", "json", "yaml", "html", "text", "doctags", "latex", "chunks"}, j.Format) || j.Output == "-" || platform.CheckDistinctPaths(j.Input, j.Output) != nil {
		return 0, ErrUsage
	}
	extra := []string{}
	model := ""
	if from == "png" {
		if !j.OCR {
			return 0, ErrUsage
		}
		info, err := os.Stat(j.Input)
		if err != nil || info.Size() > 8<<20 {
			return 0, ErrInput
		}
		data, err := os.ReadFile(j.Input)
		if err != nil || !validPNG(data) {
			return 0, ErrInput
		}
		from = "image"
	}
	if (j.OCR || j.Tables || j.Artifacts != "") && j.Pipeline != "standard" {
		return 0, ErrUsage
	}
	if j.Pipeline != "" && (from != "pdf" && from != "image" || j.Pipeline != "standard" && j.Pipeline != "native") || j.Classify && j.Fetch != "local" {
		return 0, ErrUsage
	}
	if from == "pdf" {
		f, err := os.Open(j.Input)
		if err != nil {
			return 0, ErrInput
		}
		var magic [5]byte
		_, err = io.ReadFull(f, magic[:])
		_ = f.Close()
		if err != nil || string(magic[:]) != "%PDF-" {
			return 0, ErrInput
		}
	}
	if from == "pdf" || from == "image" {
		if j.Format != "md" {
			return 0, ErrUsage
		}
		if j.Pipeline == "standard" {
			extra = append(extra, "--pipeline", "standard")
			if j.OCR || j.Tables || j.Artifacts != "" {
				args, err := j.artifactArgs()
				if err != nil {
					return 0, err
				}
				extra = append(extra, args...)
			} else {
				model = layout
				extra = append(extra, "--no-ocr", "--no-tables")
			}
		} else {
			extra = append(extra, "--pipeline", "native")
		}
	}
	if j.Format == "chunks" || j.Chunks != "" {
		if from != "html" || j.Format != "chunks" || j.Chunks != "hierarchical" && j.Chunks != "hybrid" {
			return 0, ErrUsage
		}
		if j.Chunks == "hybrid" {
			model = tokenizer
		}
		extra = append(extra, "--chunks-type", j.Chunks)
	}
	var page []byte
	fetch, mode := "none", "placeholder"
	if j.Fetch != "" {
		if from != "html" || j.Format != "json" || j.Fetch != "local" {
			return 0, ErrUsage
		}
		var err error
		page, err = inlineImages(j.Input)
		if err != nil {
			return 0, err
		}
		fetch, mode = "local", "embedded"
	}
	if j.Classify {
		model = classifier
		extra = append(extra, "--enrich-picture-classes")
	}
	if j.Cache != "" && model == "" {
		return 0, ErrUsage
	}
	if model != "" {
		if err := c.requireCache(model, j.Cache); err != nil {
			return 0, err
		}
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
	if page != nil {
		dir, err := os.MkdirTemp("", "docling-")
		if err != nil {
			return 0, ErrRun
		}
		defer func() { _ = os.RemoveAll(dir) }()
		j.Input = filepath.Join(dir, "page.html")
		if os.WriteFile(j.Input, page, 0o600) != nil {
			return 0, ErrRun
		}
	}
	size, err := out.Publish(func(path string) error {
		args := append([]string{"convert"}, extra...)
		args = append(args, "--fail-on", "partial", "--from", from, "--to", j.Format, "--html-image-fetch", fetch, "--image-export-mode", mode, "--no-enable-remote-services", "--no-allow-external-plugins", "--output-file", path, "--", platform.FileArg(j.Input))
		_, err := c.run(ctx, args...)
		return err
	}, func(r io.Reader) error { return j.verify(r, bytes.Count(page, []byte(`<img src="`))) })
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return 0, ErrRun
	}
	return size, err
}

func (j Conversion) verify(r io.Reader, images int) error {
	b, err := io.ReadAll(r)
	b = bytes.TrimSpace(b)
	if err != nil || len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return ErrRun
	}
	switch j.Format {
	case "chunks":
		index := 0
		for line := range bytes.SplitSeq(b, []byte("\n")) {
			var row struct {
				Tokens int    `json:"num_tokens"`
				Index  *int   `json:"chunk_index"`
				Text   string `json:"text"`
			}
			if json.Unmarshal(line, &row) != nil || j.Chunks == "hybrid" && row.Tokens <= 0 || row.Index == nil || *row.Index != index || strings.TrimSpace(row.Text) == "" {
				return ErrRun
			}
			index++
		}
	case "json", "yaml":
		var doc struct {
			Pictures []struct {
				Meta struct {
					Classification struct {
						Predictions []struct {
							Name       string   `json:"class_name"`
							Confidence *float64 `json:"confidence"`
						} `json:"predictions"`
					} `json:"classification"`
				} `json:"meta"`
				Image struct {
					URI string `json:"uri"`
				} `json:"image"`
			} `json:"pictures" yaml:"-"`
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
		if j.Fetch != "" {
			if len(doc.Pictures) != images {
				return ErrRun
			}
			for _, pic := range doc.Pictures {
				if j.Classify {
					predictions := pic.Meta.Classification.Predictions
					if len(predictions) == 0 {
						return ErrRun
					}
					for _, p := range predictions {
						if p.Name == "" || p.Confidence == nil || *p.Confidence < 0 || *p.Confidence > 1 {
							return ErrRun
						}
					}
				}
				if !embeddedPNG(pic.Image.URI) {
					return ErrRun
				}
			}
		}
	case "html", "doctags", "latex":
		bounds := map[string][2]string{"html": {"<!DOCTYPE html>", "</html>"}, "doctags": {"<doctag>", "</doctag>"}, "latex": {`\documentclass`, `\end{document}`}}[j.Format]
		if !bytes.HasPrefix(b, []byte(bounds[0])) || !bytes.HasSuffix(b, []byte(bounds[1])) {
			return ErrRun
		}
	}
	return nil
}
