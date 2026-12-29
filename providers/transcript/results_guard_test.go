package transcript

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/pascalandy/nicely/sdk/record"
	"github.com/rogpeppe/go-internal/txtar"
)

func TestResultsGuard(t *testing.T) {
	fixture, err := txtar.ParseFile("../../testdata/script/transcript_named_replay.txtar")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, file := range fixture.Files {
		files[file.Name] = file.Data
	}
	catalogs, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), catalogs)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"raw_transcript.txt", "raw_sentences.txt", "raw_transcript.json"}
	providertest.RequiresAll(t, Provider, "transcript run youtube", names, func(t *testing.T, results []string) providertest.FileCase {
		root := t.TempDir()
		t.Setenv("HOME", root)
		t.Setenv("XDG_STATE_HOME", root+"/state")
		t.Setenv("XDG_CONFIG_HOME", root+"/config")
		t.Setenv("XDG_CACHE_HOME", root+"/cache")
		t.Setenv("PATH", t.TempDir())
		runs, problem := record.Runs(bundle.Printer("en"))
		if problem != nil {
			t.Fatal(problem)
		}
		out := filepath.Join(root, "out", "saved")
		for _, dir := range []string{runs.Dir, out} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		record := runs.File("saved")
		if err := os.WriteFile(record, bytes.ReplaceAll(files["saved.json"], []byte("ROOT"), []byte(root)), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, name := range results {
			data := files["words.txt"]
			if strings.HasSuffix(name, ".json") {
				data = files["paragraphs.json"]
			}
			if err := os.WriteFile(filepath.Join(out, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		c := provider.Call{Path: "transcript run youtube", Flags: map[string]string{"url": "https://youtu.be/abc", "run-id": "saved"}, Printer: bundle.Printer("en")}
		return providertest.FileCase{Call: c, Protected: []string{record, out}, Refusal: contract.Verdict{Lead: contract.ResumeUnsafe, Exit: contract.ExitRuntime}}
	})
}
