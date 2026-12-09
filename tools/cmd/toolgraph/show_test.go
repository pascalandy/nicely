package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummaryCountsStatusKindAndChains(t *testing.T) {
	g, problems, err := loadGraph(repository(valid))
	if err != nil || len(problems) > 0 {
		t.Fatalf("a valid graph has problems: %v %v", err, problems)
	}
	want := `docs/tool-graph/graph.toml holds 2 collections and 7 tools
status  1 distilled, 6 candidate, still to do
kind    5 cli, 1 api, 1 os
access  0 open, 0 account, 1 paid, 6 unknown
macos   4 tools have an install: 4 chains reach a root, and 0 reach none. 3 tools have no install
linux   1 tools have an install: 1 chains reach a root, and 0 reach none. 6 tools have no install
`
	if got := g.summary(); got != want {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
	// Without the install of brew, each chain of macOS still ends, and at no root.
	g, problems, err = loadGraph(repository(strings.Replace(valid, "[tool.brew.install.macos]\ncommand = \"run the install script of brew\"\n", "", 1)))
	if err != nil || len(problems) > 0 || !strings.Contains(g.summary(), "macos   3 tools have an install: 0 chains reach a root, and 3 reach none. 4 tools have no install\n") {
		t.Errorf("a chain without a root: %v %v\n%s", err, problems, g.summary())
	}
}

// TestDescribePrintsTheChainOfATool proves one tool per line, down to the root command, on each platform.
func TestDescribePrintsTheChainOfATool(t *testing.T) {
	g, _, err := loadGraph(repository(valid))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"rembg": `rembg: cli, candidate, in video
macos
  rembg: uv tool install rembg
  uv: brew install uv
  brew: run the install script of brew, the root
linux
  rembg: no install in the graph yet, so the chain has no root
`,
		"ffmpeg": `ffmpeg: cli, candidate, in video, audio
macos
  ffmpeg: brew install ffmpeg
  brew: run the install script of brew, the root
linux
  ffmpeg: sudo pacman -S ffmpeg
  pacman: ships with the system, the root
`,
		// The graph does not say on which system a tool of kind os ships, so it prints no platform.
		"pacman": `pacman: os, candidate, in audio
  ships with a system, so it has no install. The graph does not say which system
`,
		"Deepgram": `Deepgram: api, candidate, access paid, in audio
  a web service, so it has no install
`,
		"HandBrakeCLI": `HandBrakeCLI: cli, distilled by the provider video, in video
macos
  HandBrakeCLI: no install in the graph yet, so the chain has no root
linux
  HandBrakeCLI: no install in the graph yet, so the chain has no root
`,
	}
	for name, want := range cases {
		if got := g.describe(*g.tool(name)); got != want {
			t.Errorf("describe %s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	// The tables keep the order of the file, which the issues of the graph follow.
	if g.collections[0].id != "video" || g.collections[1].id != "audio" || g.tools[0].name != "ffmpeg" || g.tools[6].name != "Deepgram" {
		t.Errorf("the graph lost the order of the file: %v %v", g.collections, g.tools)
	}
}

// TestShowPrintsEachProblem proves the command: each problem on its line with their count, or one tool, or its usage.
func TestShowPrintsEachProblem(t *testing.T) {
	root := t.TempDir()
	write := func(text string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(graphFile))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(strings.ReplaceAll(valid, `status = "distilled"`, `status = "done"`))
	var out strings.Builder
	err := run([]string{"show", root}, &out)
	if err == nil || err.Error() != "2 problems in docs/tool-graph/graph.toml; fix them as each line says" {
		t.Errorf("show returned %v", err)
	}
	want := `docs/tool-graph/graph.toml: the tool "HandBrakeCLI" has the status "done", which must be one of distilled, candidate
docs/tool-graph/graph.toml: the tool "HandBrakeCLI" names the provider "video", and its status is not distilled
`
	if out.String() != want {
		t.Errorf("show printed:\n%s", out.String())
	}
	write(valid)
	out.Reset()
	if err := run([]string{"show", root, "ffmpeg"}, &out); err != nil || !strings.HasPrefix(out.String(), "ffmpeg: cli, candidate, in video, audio\nmacos\n") {
		t.Errorf("show ffmpeg: %v\n%s", err, out.String())
	}
	if err := run([]string{"show", root, "ffmpg"}, &out); err == nil || err.Error() != "docs/tool-graph/graph.toml holds no table [tool.ffmpg]" {
		t.Errorf("show of an unknown tool returned %v", err)
	}
	if err := run([]string{"check", root}, &out); err == nil || err.Error() != usage {
		t.Errorf("an unknown command returned %v", err)
	}
}
