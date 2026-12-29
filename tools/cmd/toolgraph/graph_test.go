package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestRepositoryToolGraph checks the real docs/tool-graph/graph.toml, so `just test` fails as soon as it breaks a rule.
func TestRepositoryToolGraph(t *testing.T) {
	var out strings.Builder
	if err := run([]string{"show", "../../.."}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

// valid is a graph that breaks no rule. HandBrakeCLI and Deepgram have no install, and every tool but Deepgram has no access,
// which is unknown and not wrong.
const valid = `# A comment.
[collection.video]
label = "Video"
have = "a video"
asks = "convert, trim"
issue = 1
notes = ["ffmpeg also serves audio"]

[tool.ffmpeg]
kind = "cli"
collections = ["video", "audio"]
evidence = "list"
status = "candidate"

[tool.ffmpeg.install.macos]
with = "brew"
command = "brew install ffmpeg"

[tool.ffmpeg.install.linux]
with = "pacman"
command = "sudo pacman -S ffmpeg"

[tool.HandBrakeCLI]
kind = "cli"
collections = ["video"]
evidence = "list"
status = "distilled"
provider = "video"
external = true
[tool.rembg]
kind = "cli"
collections = ["video"]
evidence = "unverified"
status = "candidate"

[tool.rembg.install.macos]
with = "uv"
command = "uv tool install rembg"

[collection.audio]
label = "Audio"
have = "an audio file"
asks = "convert, join"
notes = []

[tool.uv]
kind = "cli"
collections = ["audio"]
evidence = "list"
status = "candidate"

[tool.uv.install.macos]
with = "brew"
command = "brew install uv"

[tool.brew]
kind = "cli"
collections = ["audio"]
evidence = "list"
status = "candidate"

[tool.brew.install.macos]
command = "run the install script of brew"

[tool.pacman]
kind = "os"
collections = ["audio"]
evidence = "unverified"
status = "candidate"

[tool.Deepgram]
kind = "api"
collections = ["audio"]
evidence = "unverified"
status = "candidate"
access = "paid"
`

func repository(text string) fstest.MapFS {
	return fstest.MapFS{graphFile: {Data: []byte(text)}}
}

// TestCheckRefusesEachBrokenGraph proves each rule of the format with a graph that breaks only that rule.
func TestCheckRefusesEachBrokenGraph(t *testing.T) {
	edit := func(old, replacement string) string {
		if !strings.Contains(valid, old) {
			t.Fatalf("the fixture lacks %q", old)
		}
		return strings.Replace(valid, old, replacement, 1)
	}
	const file = "docs/tool-graph/graph.toml: "
	cases := []struct{ name, text, want string }{
		{"a file that does not parse", edit(`label = "Video"`, `label = "Video`), file + "the file does not parse: toml: line 3"},
		{"a value of the wrong type", edit("issue = 1", `issue = "1"`), file + "the file does not parse: toml: line 6"},
		{"a tool name twice", valid + "\n[tool.ffmpeg]\nkind = \"cli\"\n", file + "the file does not parse: toml: line 78 (last key \"tool\"): Key 'tool.ffmpeg' has already been defined"},
		{"a collection ID twice", valid + "\n[collection.audio]\nlabel = \"Sound\"\n", file + "the file does not parse: toml: line 78 (last key \"collection\"): Key 'collection.audio' has already been defined"},
		{"an unknown key", edit(`provider = "video"`, "provider = \"video\"\nprovder = \"video\""), file + `the key "tool.HandBrakeCLI.provder" is unknown`},
		{"a collection without label", edit("label = \"Video\"\n", ""), file + `the collection "video" lacks the required key "label"`},
		{"a collection without have", edit("have = \"a video\"\n", ""), file + `the collection "video" lacks the required key "have"`},
		{"a collection without asks", edit(`asks = "convert, trim"`, `asks = ""`), file + `the collection "video" lacks the required key "asks"`},
		{"a collection without notes", edit("notes = []\n", ""), file + `the collection "audio" lacks the required key "notes"`},
		{"an issue that is no number of GitHub", edit("issue = 1", "issue = 0"), file + `the collection "video" has the issue 0, which is no GitHub issue number`},
		{"an issue twice", edit("notes = []", "notes = []\nissue = 1"), file + `the collections "video" and "audio" have the same issue 1`},
		{"a tool without kind", edit("kind = \"api\"\n", ""), file + `the tool "Deepgram" lacks the required key "kind"`},
		{"a kind outside the three values", edit(`kind = "api"`, `kind = "API"`), file + `the tool "Deepgram" has the kind "API", which must be one of cli, api, os`},
		{"an access outside the three values", edit(`access = "paid"`, `access = "free"`), file + `the tool "Deepgram" has the access "free", which must be one of open, account, paid`},
		{"a tool without evidence", edit("evidence = \"unverified\"\nstatus = \"candidate\"\n\n[tool.rembg.install", "status = \"candidate\"\n\n[tool.rembg.install"), file + `the tool "rembg" lacks the required key "evidence"`},
		{"a tool without status", edit("evidence = \"unverified\"\nstatus = \"candidate\"\n\n[tool.rembg.install", "evidence = \"unverified\"\n\n[tool.rembg.install"), file + `the tool "rembg" lacks the required key "status"`},
		{"a status outside the two values", edit("evidence = \"unverified\"\nstatus = \"candidate\"\n\n[tool.rembg.install", "evidence = \"unverified\"\nstatus = \"planned\"\n\n[tool.rembg.install"), file + `the tool "rembg" has the status "planned", which must be one of distilled, candidate`},
		{"a tool without collections", edit("collections = [\"video\"]\nevidence = \"unverified\"", `evidence = "unverified"`), file + `the tool "rembg" names no collection under collections`},
		{"an empty collections", edit("collections = [\"video\"]\nevidence = \"unverified\"", "collections = []\nevidence = \"unverified\""), file + `the tool "rembg" names no collection under collections`},
		{"a collections entry that names no collection", edit(`collections = ["video", "audio"]`, `collections = ["video", "sound"]`), file + `the tool "ffmpeg" names "sound" under collections, and no table [collection.sound] exists`},
		{"a collections entry twice", edit(`collections = ["video", "audio"]`, `collections = ["video", "video"]`), file + `the tool "ffmpeg" names "video" twice under collections`},
		{"a distilled tool without provider", edit("provider = \"video\"\n", ""), file + `the tool "HandBrakeCLI" is distilled and names no provider`},
		{"an external candidate", edit(`access = "paid"`, `external = true`), file + `the tool "Deepgram" sets external = true, which requires distilled status`},
		{"a candidate with a provider", edit("status = \"distilled\"\nprovider", "status = \"candidate\"\nprovider"), file + `the tool "HandBrakeCLI" names the provider "video", and its status is not distilled`},
		{"an install platform outside the two values", edit("[tool.ffmpeg.install.linux]", "[tool.ffmpeg.install.windows]"), file + `the tool "ffmpeg" has an install for "windows", which must be one of macos, linux`},
		{"an install that is no table", edit("evidence = \"unverified\"\nstatus = \"candidate\"\n\n[tool.Deepgram]", "evidence = \"unverified\"\nstatus = \"candidate\"\ninstall = \"pacman\"\n\n[tool.Deepgram]"), file + `the tool "pacman" has an install that holds no platform. Write [tool.pacman.install.macos] or [tool.pacman.install.linux]`},
		{"an install without command", edit("with = \"uv\"\ncommand = \"uv tool install rembg\"", `with = "uv"`), file + `the tool "rembg" lacks the required key "command" in its install for macos`},
		{"a with that names no tool", edit(`with = "uv"`, `with = "pipx"`), file + `the tool "rembg" installs with "pipx" on macos, and no table [tool.pipx] exists`},
		{"a with that loops", edit("[tool.brew.install.macos]\n", "[tool.brew.install.macos]\nwith = \"rembg\"\n"), file + `the tool "brew" starts an install chain on macos that loops: brew, rembg, uv, then brew again`},
		{"a with that loops through a tool of kind os", edit("status = \"candidate\"\n\n[tool.Deepgram]", "status = \"candidate\"\n\n[tool.pacman.install.linux]\nwith = \"ffmpeg\"\ncommand = \"x\"\n\n[tool.Deepgram]"), file + `the tool "ffmpeg" starts an install chain on linux that loops: ffmpeg, pacman, then ffmpeg again`},
		{"a with that names its own tool", edit("with = \"brew\"\ncommand = \"brew install uv\"", "with = \"uv\"\ncommand = \"brew install uv\""), file + `the tool "uv" starts an install chain on macos that loops: uv, then uv again`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, problems, err := loadGraph(repository(tc.text))
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != 1 || !strings.HasPrefix(problems[0], tc.want) {
				t.Errorf("want one problem that starts with %q, got:\n%s", tc.want, strings.Join(problems, "\n"))
			}
		})
	}
}

func TestProviderManifest(t *testing.T) {
	const manifest = "providers/video/manifest.toml"
	local := strings.Replace(valid, "external = true", "external = false", 1)
	for _, tc := range []struct {
		graph         string
		present, pass bool
	}{
		{valid, false, true},
		{local, true, true},
		{local, false, false},
		{strings.Replace(local, "external = false", "", 1), false, false},
	} {
		files := repository(tc.graph)
		if tc.present {
			files[manifest] = &fstest.MapFile{}
		}
		_, problems, err := loadGraph(files)
		if err != nil || (len(problems) == 0) != tc.pass || !tc.pass && !strings.Contains(problems[0], manifest) {
			t.Errorf("provider manifest: %v %v", problems, err)
		}
	}
}
