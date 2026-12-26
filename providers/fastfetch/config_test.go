package fastfetch

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestConfigShape refuses what fastfetch would skip or replace with exit 0.
func TestConfigShape(t *testing.T) {
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "i.png"), png)
	render := func(text string) provider.Call {
		return call("render", nil, "config", write(t, filepath.Join(dir, "c.jsonc"), text))
	}
	bad, module, logo := usage(client.CodeConfigInvalid), usage(client.CodeModuleInvalid), usage(client.CodeLogoInvalid)
	cases := []refusal{}
	for text, want := range map[string]contract.Verdict{
		`{"modules":5}`: bad, `{"modules":[5]}`: bad, `{"modules":[{"key":"x"}]}`: bad, `{"modules":["nope"]}`: module, `{"modules":[{"type":"nope"}]}`: module,
		`{"logo":5}`: bad, `{"logo":{"type":5}}`: bad, `{"logo":"nope"}`: logo, `{"logo":{"source":"nope"}}`: logo, `{"logo":{"type":"small","source":"z/OS"}}`: logo,
		`{"logo":{"type":"kitty-icat","source":"i.png"}}`: logo, `{"logo":{"type":"chafa","source":"i.png"}}`: logo, `{"logo":{"type":"sixel","source":"i.png"}}`: logo,
		`{"logo":{"type":"file","source":"$HOME/x"}}`: usage(client.CodePathNotFound), `{"logo":{"type":"file","source":"` + image + `"}}`: logo,
		`{"modules":[{"type":"os","format":"lua:return 1"}]}`: usage(client.CodeProgramBlocked),
	} {
		cases = append(cases, refusal{text, unused, render(text), want})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			write(t, tc.call.Flags["config"], tc.name)
			refuses(t, tc.call, tc.want, dir)
		})
	}
}

// TestValidLogos accepts each config that draws no logo, and a text that starts with a hyphen.
func TestValidLogos(t *testing.T) {
	fake(t, found+`/bin/cat "$2"`)
	for _, logo := range []string{`"none"`, `"NONE"`, `{"source":"none"}`, `{"source":"none","type":"auto"}`, `{"source":"none","type":"small"}`, `{"source":"arch","type":"none"}`, `{"source":"---","type":"data-raw"}`} {
		config := write(t, filepath.Join(t.TempDir(), "c.jsonc"), `{"modules":["os"],"logo":`+logo+`}`)
		if got := data(t, call("render", nil, "config", config)); !strings.Contains(got["text"].(string), logo) {
			t.Errorf("%s: got %+v", logo, got)
		}
	}
	fake(t, found+`echo "$*"`)
	if text := data(t, call("render", []string{"os"}, "logo", "none"))["text"].(string); !strings.Contains(text, "--logo-type none") {
		t.Errorf("got %q", text)
	}
}

// TestShapeInEachCommand checks a preset of the user as a config, and each command that takes one.
func TestShapeInEachCommand(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "presets", "examples"), 0o700); err != nil {
		t.Fatal(err)
	}
	preset := filepath.Join(folder, "presets", "examples", "2.jsonc")
	cases := map[string]contract.Verdict{
		`{"modules":["nope"]}`: usage(client.CodeModuleInvalid), `{"modules":["os"],"logo":{"type":"chafa","source":"i.png"}}`: usage(client.CodeLogoInvalid),
		`{"modules":["os"],"logo":{"type":"file","source":"$HOME/x"}}`: usage(client.CodePathNotFound),
	}
	for text, want := range cases {
		for _, command := range []string{"show", "render", "watch", "run"} {
			for _, flags := range [][]string{{"preset", "examples/2"}, {"config", preset}} {
				t.Run(command+" "+flags[0]+" "+text, func(t *testing.T) {
					fake(t, unused)
					write(t, preset, text)
					t.Setenv("DATA", folder)
					refuses(t, call(command, nil, flags...), want, folder)
				})
			}
		}
	}
}

// TestConfigReachesTheTool checks the copy that fastfetch gets: the file of a logo, and the JSON form of a module.
func TestConfigReachesTheTool(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "$HOME.txt", "ART")
	fake(t, `case " $* " in *" --json "*) case "$(/bin/cat "$2")" in *'"display"'*) echo '[{"type":"Display","result":{"name":"x"}}]' ;; esac ;; *) /bin/cat "$2" ;; esac`)
	config := write(t, "c.jsonc", `{"modules":[{"type":"Monitor"}],"logo":{"type":"file","source":"$HOME.txt","padding":{"top":1}}}`)
	if got := data(t, call("show", nil, "config", config)); got["count"] != 1 {
		t.Fatalf("got %+v", got)
	}
	if text := data(t, call("render", nil, "config", config))["text"].(string); strings.Contains(text, "$HOME") || !strings.Contains(text, "logo.txt") || !strings.Contains(text, "Monitor") {
		t.Fatalf("got %s", text)
	}
}

// TestProgramList shows the shell and its parameter, because they decide what starts.
func TestProgramList(t *testing.T) {
	config := write(t, filepath.Join(t.TempDir(), "c"), `{"modules":[{"type":"command","shell":"/bin/touch","param":"made","text":"x"},{"type":"os","format":"LUA:dofile('a')"},{"type":"command","text":7}]}`)
	fake(t, unused)
	want := []client.Program{{Kind: "module", Command: "x", Shell: "/bin/touch", Param: "made"}, {Kind: "lua", Command: "LUA:dofile('a')"}, {Kind: "module", Command: "7"}}
	if got := data(t, call("run", nil, "config", config, "dry-run", "true"))["programs"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if text := human(t, call("run", nil, "config", config, "dry-run", "true")); !strings.Contains(text, "/bin/touch made x") {
		t.Fatalf("got %q", text)
	}
}

func TestLimitsAndPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	refuse(t, dir, []refusal{
		{"large config", unused, call("show", nil, "config", write(t, "large", strings.Repeat(" ", 1_000_001))), usage(contract.UsageInvalid)},
		{"large logo", unused, call("render", nil, "logo-type", "file", "logo", write(t, "logo", strings.Repeat("a", 32_000_001))), usage(contract.UsageInvalid)},
	})
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	fake(t, unused)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	data(t, call("config create", []string{"link/../new.jsonc"}, "dry-run", "true"))
	data(t, call("config create", []string{"link/../new.jsonc"}))
	if info, err := os.Stat("far/new.jsonc"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
}

// TestCompetingWriter keeps what another program wrote in the output during the command.
func TestCompetingWriter(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "kept.jsonc", "old")
	fake(t, "")
	tool, err := os.ReadFile(filepath.Join(os.Getenv("PATH"), "fastfetch"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(os.Getenv("PATH"), "fastfetch"), strings.Replace(string(tool), "--gen-config) ", "--gen-config) printf other > kept.jsonc; ", 1))
	c := call("config create", []string{"kept.jsonc"}, "force", "true")
	c.Printer, c.JSON = testPrinter(t), true
	if got := registry(t).Decide(run(c)); got != failed(client.CodeOutputConflict) {
		t.Fatalf("got %+v", got)
	}
	if left, err := os.ReadFile("kept.jsonc"); err != nil || string(left) != "other" {
		t.Fatalf("%q %v", left, err)
	}
}
