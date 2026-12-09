package main

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const readme = `# Tool graph

## Format

The keys.

## How to read the evidence

| Mark | Meaning |
|---|---|
| ` + "`list`" + ` | Named in a list |

Kinds: three.

## Later

Not in an issue.
`

const legend = "## How to read the evidence\n\n| Mark | Meaning |\n|---|---|\n| `list` | Named in a list |\n\nKinds: three."

const videoBody = "## Collection\n\n" +
	"`video` (Video) holds 3 tools: 3 cli, 0 api, 0 os.\n\n" +
	"The name passes the test of the tool graph: a person says \"I have a video and I want to…\".\n\n" +
	"A person asks to: convert, trim.\n\n" +
	"## Tools\n\n" +
	"The order is not a ranking. Nothing here is prioritized, and no candidate is promised.\n\n" +
	"| Tool | Kind | Access | Evidence | Status |\n|---|---|---|---|---|\n" +
	"| ffmpeg | cli | unknown | list | candidate |\n" +
	"| HandBrakeCLI | cli | unknown | list | distilled |\n" +
	"| rembg | cli | unknown | unverified | candidate |\n\n" +
	"## Notes\n\n- ffmpeg also serves audio\n\n" +
	legend + "\n\nRendered from `docs/tool-graph/graph.toml` by `just tool-issues`. Change the graph, not this issue.\n"

// TestCollectionBody proves the structure of a collection issue: sentence, table, notes, legend, then the footer line.
// A tool appears in the issue of its main collection only: ffmpeg also serves audio, and the body of audio leaves it out.
func TestCollectionBody(t *testing.T) {
	g, _, err := loadGraph(repository(valid))
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.collectionBody(g.collections[0], legend)
	if err != nil || got != videoBody {
		t.Errorf("the body of video: %v\n%s", err, got)
	}
	got, err = g.collectionBody(g.collections[1], legend)
	for _, want := range []string{"`audio` (Audio) holds 4 tools: 2 cli, 1 api, 1 os.", "|---|---|---|---|---|\n| uv | cli | unknown | list | candidate |\n", "| Deepgram | api | paid | unverified | candidate |\n", "\n## Notes\n\n- None yet\n\n## How to read"} {
		if err != nil || !strings.Contains(got, want) {
			t.Errorf("the body of audio lacks %q: %v\n%s", want, err, got)
		}
	}
	if piped := cell("a|b"); piped != `a\|b` {
		t.Errorf("a pipe would split the cell: %s", piped)
	}
}

// TestEpicBody proves the rows of the Epic: the issue of a collection, or pending until it has one.
func TestEpicBody(t *testing.T) {
	g, _, err := loadGraph(repository(valid))
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.epicBody(legend)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The tool graph holds 7 tools in 2 collections.",
		"| `video` | Video | a video | 3 | #1 |\n| `audio` | Audio | an audio file | 4 | pending |\n\nOne candidate",
		"\n\n" + legend + "\n\nRendered from `docs/tool-graph/graph.toml` by `just tool-issues`. Change the graph, not this issue.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the Epic lacks %q:\n%s", want, got)
		}
	}
	if !strings.HasSuffix(got, "\n"+footer+"\n") {
		t.Error("the footer is not the last line of the Epic")
	}
	if _, err := readLegend(fstest.MapFS{"docs/tool-graph/README.md": {Data: []byte("# Tool graph\n")}}); err == nil {
		t.Error("a README without the legend passed")
	}
}

// TestRepositoryIssueBodies renders each issue of the real graph, with the legend of its README.
func TestRepositoryIssueBodies(t *testing.T) {
	fsys := os.DirFS("../../..")
	g, _, err := loadGraph(fsys)
	if err != nil {
		t.Fatal(err)
	}
	legend, err := readLegend(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(legend, legendTitle+"\n\n| Mark | Meaning |") || !strings.HasSuffix(legend, "macOS or Linux.") {
		t.Errorf("the legend of the README:\n%s", legend)
	}
	listed := 0
	for _, c := range g.collections {
		body, err := g.collectionBody(c, legend)
		rows := strings.Count(body, "\n| ") - strings.Count(legend, "\n| ") - 1
		if err != nil || rows != len(g.mainTools(c.id)) || rows == 0 || !strings.HasSuffix(body, "\n"+footer+"\n") {
			t.Errorf("the body of %s has %d rows for %d tools: %v", c.id, rows, len(g.mainTools(c.id)), err)
		}
		listed += rows
	}
	if listed != len(g.tools) {
		t.Errorf("the issues list %d tools, and the graph holds %d", listed, len(g.tools))
	}
	if _, err := g.epicBody(legend); err != nil {
		t.Error(err)
	}
}
