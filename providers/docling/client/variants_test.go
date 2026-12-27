package client

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyVariants(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if validPNG(b.Bytes()[:33]) || validPNG(append(b.Bytes(), 0)) {
		t.Fatal("accepted incomplete or trailing PNG data")
	}
	for _, s := range []string{`{"chunk_index":1,"text":"x"}`, `{"chunk_index":0,"text":" "}`, `{"text":"x"}`, `{"chunk_index":0,"text":"x"}{}`} {
		if !errors.Is((Conversion{Format: "chunks"}).verify(strings.NewReader(s), 0), ErrRun) {
			t.Error(s)
		}
	}
	for _, pics := range []string{`[]`, `[{"image":{"uri":"https://example.com/a.png"}}]`, `[{"image":{"uri":"data:image/png;base64,iVBORw0KGgo="}}]`} {
		s := `{"schema_name":"DoclingDocument","version":"1","body":{},"pictures":` + pics + `}`
		if !errors.Is((Conversion{Format: "json", Fetch: "local"}).verify(strings.NewReader(s), 1), ErrRun) {
			t.Error(s)
		}
	}
}

func TestLocalResources(t *testing.T) {
	hub := t.TempDir()
	t.Setenv("HF_HUB_CACHE", hub)
	for _, model := range []string{layout, classifier, tokenizer} {
		c := Client{}
		if !errors.Is(c.requireCache(model, ""), ErrCache) {
			t.Fatal(model)
		}
		dir := filepath.Join(hub, "models--"+model)
		rev := strings.Repeat("a", 40)
		snap := filepath.Join(dir, "snapshots", rev)
		for _, d := range []string{snap, filepath.Join(dir, "refs")} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "refs", "main"), []byte(rev), 0o600); err != nil {
			t.Fatal(err)
		}
		names := []string{"config.json", "preprocessor_config.json", "model.safetensors"}
		if model == tokenizer {
			names = []string{"config.json", "tokenizer.json", "tokenizer_config.json", "special_tokens_map.json", "vocab.txt", "sentence_bert_config.json"}
		}
		for _, name := range names {
			if !errors.Is(c.requireCache(model, ""), ErrCache) {
				t.Fatalf("%s accepted incomplete snapshot before %s", model, name)
			}
			if err := os.WriteFile(filepath.Join(snap, name), []byte("fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.requireCache(model, ""); err != nil {
			t.Fatal(model, err)
		}
	}
}

func TestHybridRequiresTokenCount(t *testing.T) {
	j := Conversion{Format: "chunks", Chunks: "hybrid"}
	for _, v := range []string{"null", "0", "-1", "3"} {
		err := j.verify(strings.NewReader(`{"chunk_index":0,"text":"Quartz","num_tokens":`+v+`}`), 0)
		if (err == nil) != (v == "3") {
			t.Error(v, err)
		}
	}
}

func TestRejectRemoteCache(t *testing.T) {
	c := Client{}
	if err := c.requireCache(layout, "https://example.com/models"); !errors.Is(err, ErrUsage) {
		t.Fatal(err)
	}
}
