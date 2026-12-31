package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
)

type providerCode struct {
	Commands map[string]bool
	Programs []string
	Names    map[string]string
}

func TestProviderPrograms(t *testing.T) {
	// The root module owns the SDK. Run one typed inspection for the entire catalog.
	cmd := exec.CommandContext(t.Context(), "go", "run", "tools/cmd/distill/testdata/inspect.go")
	cmd.Dir = "../../.."
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]providerCode
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	t.Run("declarations", func(t *testing.T) {
		code := catalog["testdata/programcheck"]
		want := []string{"assignment", "command", "constant", "context", "declared", "literal", "lookup", "positional", "probe", "runner-assignment", "sha256sum", "variable"}
		if got := slices.Sorted(maps.Keys(code.Names)); !slices.Equal(got, want) {
			t.Errorf("program uses %v, want %v", got, want)
		}
		// Effects are present only on the group.
		if code.Commands["programcheck features"] || !code.Commands["programcheck features show"] {
			t.Errorf("wrong executable commands: %v", code.Commands)
		}
	})
	const parent = "../../../providers"
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read providers: %v", err)
	}
	// These providers predate proof inventories, call an HTTP API, or still need approved helper versions.
	baseline := map[string]string{
		"agent inventory lacks codex":         "original agent provider, outside distillation",
		"eagle missing inventory.toml":        "HTTP API provider, outside CLI distillation",
		"skill missing inventory.toml":        "bundled skill provider, outside distillation",
		"transcript inventory lacks uv":       "original transcript provider, outside distillation",
		"transcript inventory lacks python3":  "original transcript interpreter, outside distillation",
		"autoeditor inventory lacks yt-dlp":   "URL downloads need a pinned downloader",
		"editly inventory lacks ffmpeg":       "rendering needs a pinned encoder",
		"editly inventory lacks ffprobe":      "rendering needs a pinned media probe",
		"editly inventory lacks xvfb-run":     "headless rendering needs a pinned display launcher",
		"subliminal inventory lacks ffprobe":  "media inspection needs a pinned probe",
		"subliminal inventory lacks mkvmerge": "subtitle inspection needs a pinned Matroska tool",
		"taskwarrior inventory lacks git":     "Git sync needs a pinned Git executable",
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			t.Errorf("linked provider: %s", entry.Name())
		}
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		code, ok := catalog["providers/"+name]
		if !ok {
			t.Errorf("%s: no production Go package", name)
			continue
		}
		missing, err := programGaps(filepath.Join(parent, name), code)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, gap := range missing {
			key := name + " " + gap
			if _, ok := baseline[key]; !ok {
				t.Error(key)
			}
			delete(baseline, key)
		}
	}
	for key, reason := range baseline {
		t.Errorf("remove stale baseline %q (%s)", key, reason)
	}
}

func programGaps(dir string, code providerCode) ([]string, error) {
	var gaps []string
	for name, pos := range code.Names {
		if !slices.Contains(code.Programs, name) {
			gaps = append(gaps, fmt.Sprintf("%s: declare %s in manifest.toml", pos, name))
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "inventory.toml"))
	if errors.Is(err, os.ErrNotExist) {
		if len(code.Programs) == 0 {
			gaps = append(gaps, "missing inventory.toml")
		}
		for _, name := range code.Programs {
			gaps = append(gaps, "inventory lacks "+name)
		}
		return gaps, nil
	}
	if err != nil {
		return nil, err
	}
	inv, ds := inventory.Decode("inventory.toml", data)
	if len(ds) != 0 {
		return nil, fmt.Errorf("inventory: %v", ds)
	}
	programs := inv.ProgramVersions()
	programs[inv.Tool.Executable] = inv.Tool.Version
	for _, name := range code.Programs {
		if _, ok := programs[name]; !ok {
			gaps = append(gaps, "inventory lacks "+name)
		}
	}
	for name := range programs {
		if !slices.Contains(code.Programs, name) {
			gaps = append(gaps, "manifest lacks "+name)
		}
	}
	return gaps, commandJobs(dir, code.Commands)
}

func TestProgramDeclarations(t *testing.T) {
	dir := t.TempDir()
	check := func(code providerCode, want ...string) {
		t.Helper()
		gaps, err := programGaps(dir, code)
		slices.Sort(gaps)
		if err != nil || !slices.Equal(gaps, want) {
			t.Errorf("got %v, %v, want %v", gaps, err, want)
		}
	}
	check(providerCode{}, "missing inventory.toml")
	check(providerCode{Programs: []string{"codex", "extra"}}, "inventory lacks codex", "inventory lacks extra")
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile("../../../providers/avifenc/inventory.toml")
	if err != nil {
		t.Fatal(err)
	}
	write("inventory.toml", data)
	code := providerCode{Programs: []string{"avifenc", "avifdec"}, Names: map[string]string{"avifdec": "main.go:1"}}
	if _, err := programGaps(dir, code); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("absent progress: %v", err)
	}
	write("progress.toml", []byte("broken"))
	if _, err := programGaps(dir, code); err == nil {
		t.Error("malformed progress passed")
	}
	write("progress.toml", []byte("skill='"+strings.Repeat("a", 40)+"'"+`
waves=[{id=1,chosen='all'}]
[[jobs]]
id='encode'
source='avifenc'
class='command'
command='avifenc encode'
status='implemented'
owner='tester'
wave=1
`))
	if _, err := programGaps(dir, code); err == nil || !strings.Contains(err.Error(), "executable manifest command") {
		t.Errorf("absent command passed: %v", err)
	}
	code.Commands = map[string]bool{"avifenc encode": true}
	check(code)
	code.Programs = []string{"avifenc", "extra"}
	check(code, "inventory lacks extra", "main.go:1: declare avifdec in manifest.toml", "manifest lacks avifdec")
	write("inventory.toml", []byte("broken"))
	if _, err := programGaps(dir, code); err == nil {
		t.Error("malformed inventory passed")
	}
}
