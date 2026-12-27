package client

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/runner"
)

var (
	ErrCache = errors.New("local Docling resources missing")
	revision = regexp.MustCompile("^[0-9a-f]{40}$")
)

const (
	classifier = "docling-project--DocumentFigureClassifier-v2.5"
	layout     = "docling-project--docling-layout-heron"
	tokenizer  = "sentence-transformers--all-MiniLM-L6-v2"
)

func hubPath() string {
	if hub := os.Getenv("HF_HUB_CACHE"); hub != "" {
		return hub
	}
	home := os.Getenv("HF_HOME")
	if home == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(cache, "huggingface")
	}
	return filepath.Join(home, "hub")
}

// Resolve the same main snapshot that the offline Hub client will use.
// A tokenizer needs its sentence limit but no embedding weights.
func (c *Client) requireCache(model, cache string) error {
	hub := hubPath()
	if cache != "" {
		if strings.Contains(cache, "://") {
			return ErrUsage
		}
		var err error
		hub, err = filepath.Abs(cache)
		if err != nil {
			return ErrCache
		}
	}
	if !filepath.IsAbs(hub) {
		return ErrCache
	}
	dir := filepath.Join(hub, "models--"+model)
	ref := filepath.Join(dir, "refs", "main")
	info, err := os.Stat(ref)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 42 {
		return ErrCache
	}
	data, err := os.ReadFile(ref)
	rev := strings.TrimSpace(string(data))
	if err != nil || !revision.MatchString(rev) {
		return ErrCache
	}
	files := []string{"config.json", "preprocessor_config.json", "model.safetensors"}
	if model == tokenizer {
		files = []string{"config.json", "tokenizer.json", "tokenizer_config.json", "sentence_bert_config.json", "special_tokens_map.json", "vocab.txt"}
	}
	for _, name := range files {
		info, err := os.Stat(filepath.Join(dir, "snapshots", rev, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return ErrCache
		}
	}
	c.env = runner.Environ(c.env, map[string]string{"HF_HUB_CACHE": hub, "HUGGINGFACE_HUB_CACHE": hub, "TRANSFORMERS_CACHE": hub, "HF_HUB_DISABLE_TELEMETRY": "1"})
	return nil
}

// Local artifacts are mandatory for OCR and table recognition. Docling must
// never fall back to an engine that prepares its own models.
func (j Conversion) artifactArgs() ([]string, error) {
	if j.Artifacts == "" {
		return nil, ErrCache
	}
	if strings.Contains(j.Artifacts, "://") || j.Cache != "" {
		return nil, ErrUsage
	}
	root, err := filepath.Abs(j.Artifacts)
	if err != nil {
		return nil, ErrCache
	}
	required := map[string][]string{layout: {"config.json", "model.safetensors", "preprocessor_config.json"}}
	args := []string{"--artifacts-path", root}
	if j.OCR {
		required["RapidOcr"] = []string{"PP-OCRv6_det_small.onnx", "PP-OCRv6_rec_small.onnx", "ch_ppocr_mobile_v2.0_cls_mobile.onnx"}
		args = append(args, "--ocr", "--ocr-engine", "rapidocr")
	} else {
		args = append(args, "--no-ocr")
	}
	if j.Tables {
		required["docling-project--docling-models/model_artifacts/tableformer/accurate"] = []string{"tm_config.json", "tableformer_accurate.safetensors"}
		args = append(args, "--tables")
	} else {
		args = append(args, "--no-tables")
	}
	for dir, names := range required {
		for _, name := range names {
			info, err := os.Stat(filepath.Join(root, dir, name))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return nil, ErrCache
			}
		}
	}
	return args, nil
}
