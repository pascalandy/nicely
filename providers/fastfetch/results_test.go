package fastfetch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestShow(t *testing.T) {
	fake(t, `[ "$1 $2 $3 $4 $5 $6" = "--config none --json --structure os:display --stat" ] || exit 3
`+says(`[{"type":"OS","result":{"name":"A\u001b[31m"},"stat":1.234},{"type":"Display","error":"no\tscreen","stat":0.5}]`))
	c := call("show", []string{"OS", "monitor"}, "timings", "true")
	got := data(t, c)
	facts := got["facts"].([]client.Fact)
	if got["count"] != 2 || got["undetected"] != 1 || string(facts[0].Value) != `{"name":"A\u001b[31m"}` || *facts[0].Milliseconds != 1.234 || facts[1].Reason != "no\tscreen" {
		t.Fatalf("got %+v", got)
	}
	want := `OS: {"name":"A\u001b[31m"}  [1.23 ms]` + "\n" + `Display: not detected ("no\tscreen")  [0.5 ms]` + "\n"
	if text := human(t, c); text != want {
		t.Fatalf("got %q, want %q", text, want)
	}
}

func TestDefaultReportHasNoDrawing(t *testing.T) {
	fake(t, `[ "$*" = "--config none --json" ] || exit 3
`+says(`[{"type":"OS","result":0},{"type":"Break","error":"Unsupported for JSON format"}]`))
	if got := data(t, call("show", nil)); got["count"] != 1 || got["undetected"] != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestConfigText checks that fastfetch reads the text that was checked, without comments.
func TestConfigText(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("DATA", folder)
	if err := os.MkdirAll(filepath.Join(folder, "presets", "examples"), 0o700); err != nil {
		t.Fatal(err)
	}
	const text = "\uFEFF{ // \"note\"\n \"modules\": [ \"os\", /* , ] */ ], \"a\": \"//,]\\\"/*\", }"
	config := write(t, filepath.Join(folder, "presets", "examples", "2.jsonc"), text)
	fake(t, found+`/bin/cat "$2"`)
	want := map[string]any{"modules": []any{"os"}, "a": "//,]\"/*"}
	for _, flags := range [][]string{{"config", config}, {"preset", "examples/2"}, {"preset", "examples/2.jsonc"}} {
		var got map[string]any
		if err := json.Unmarshal([]byte(data(t, call("render", nil, flags...))["text"].(string)), &got); err != nil {
			t.Fatal(err)
		}
		if a, b := mustJSON(t, got), mustJSON(t, want); a != b {
			t.Errorf("%v: got %s, want %s", flags, a, b)
		}
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	out, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestRenderCleansText(t *testing.T) {
	fake(t, found+`printf '\033[1mOS\033[0m: a\033]0;title\007b\001\tc\n'; [ "$6 $7" = "--pipe true" ] || echo "$*"`)
	got := data(t, call("render", []string{"os"}))
	if text := got["text"].(string); !strings.HasPrefix(text, "OS: ab\tc\n") || got["image"] != false {
		t.Fatalf("got %q", text)
	}
	if text := data(t, call("render", []string{"os"}, "color", "true", "show-errors", "true"))["text"].(string); !strings.HasPrefix(text, "\x1b[1mOS") || !strings.Contains(text, "--show-errors --pipe false") {
		t.Fatalf("got %q", text)
	}
}

func TestWatch(t *testing.T) {
	fake(t, found+`case "$*" in *"--logo-type none --structure cpu --dynamic-interval 50 --pipe true") ;; *) exit 3 ;; esac
printf '\033[?1049h'; n=0
while :; do n=$((n+1)); printf '\033[H\033[Kn: %s\n\033[J' "$n"; [ $n -gt 50 ] && exec /bin/sleep 20; done
`)
	got := data(t, call("watch", []string{"cpu"}, "interval", "50", "frames", "3"))
	if frames := got["frames"].([]string); !slices.Equal(frames, []string{"n: 1\n", "n: 2\n", "n: 3\n"}) || got["changed"] != true || got["count"] != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	config := write(t, filepath.Join(dir, "c"), `{"logo":{"type":"command-raw","source":"echo L"},"modules":[{"type":"command","text":"echo hi"}]}`)
	ran := filepath.Join(dir, "ran")
	fake(t, `echo x > "`+ran+`"
if [ "$3" = "--json" ]; then echo '[{"type":"Command","result":"hi"}]'; else echo L hi; fi
`)
	plan := data(t, call("run", nil, "config", config, "dry-run", "true"))
	want := []client.Program{{Kind: "logo", Command: "echo L"}, {Kind: "module", Command: "echo hi"}}
	if !slices.Equal(plan["programs"].([]client.Program), want) || plan["dry_run"] != true || plan["pending_checks"] == nil {
		t.Fatalf("got %+v", plan)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the dry run started fastfetch on the config")
	}
	if got := data(t, call("run", nil, "config", config)); got["count"] != 1 || got["program_count"] != 2 {
		t.Fatalf("got %+v", got)
	}
	if got := data(t, call("run", nil, "config", config, "text", "true")); got["text"] != "L hi\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestLists(t *testing.T) {
	t.Setenv("DATA", "/data")
	fake(t, unused)
	for path, want := range map[string]string{
		"modules list":  "Battery  fact  Print battery\nBIOS  fact  Print BIOS\nBreak  drawing  Print an empty line\nColors  drawing  Colors\nCommand  program  Run scripts\nCPU  fact  Print CPU\nCustom  fact  Print a text\nDisplay  fact  Print screens\nMonitor  fact  Same as Display\nOS  fact  Print OS\nWeather  network  Print weather\n",
		"logos list":    "arch, archmerge\narch_small\nz/OS\n",
		"presets list":  "ci\nexamples/2\nlost\n",
		"features list": "drm\nLua 5.5\n",
		"paths config":  "/a/\n/b/\n",
		"paths data":    "/data/\n/nope/\n",
		"structure":     "OS\nCPU\nColors\n",
		"logos show":    "arch:\n /\\\n\narch_small:\n ^\nz/OS:\n zz: \n",
	} {
		if got := human(t, call(path, nil)); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	got := data(t, call("logos show", []string{"ArchMerge"}))
	if arts := got["logos"].([]client.Art); got["count"] != 1 || arts[0].Text != " /\\\n" || got["lines"] != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestDriftedLists(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "fastfetch"), "#!/bin/sh\n[ \"$1\" = --version ] && { echo fastfetch 2.72.0; exit 0; }\necho '?'\necho\n")
	if err := os.Chmod(filepath.Join(bin, "fastfetch"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, path := range []string{"modules list", "logos list", "logos show", "paths config", "paths data"} {
		refuses(t, call(path, nil), failed(contract.Runtime), bin)
	}
}

func TestCreateConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	kept := write(t, "kept.jsonc", "kept")
	if err := os.Mkdir("folder", 0o700); err != nil {
		t.Fatal(err)
	}
	create := func(output string, flags ...string) func(...string) fields {
		return func(modules ...string) fields {
			return data(t, call("config create", append([]string{output}, modules...), flags...))
		}
	}
	refuse(t, ".", []refusal{
		{"occupied output", unused, call("config create", []string{kept}), usage(contract.ConfirmationRequired)},
		{"folder as output", unused, call("config create", []string{"folder"}, "force", "true"), usage(contract.UsageInvalid)},
		{"missing parent", unused, call("config create", []string{"nope/x"}), usage(client.CodePathNotFound)},
		{"network module", unused, call("config create", []string{"x", "weather"}), usage(client.CodeNetworkBlocked)},
		{"unknown module", unused, call("config create", []string{"x", "nope"}), usage(client.CodeModuleInvalid)},
	})
	fake(t, unused)
	if got := create("-new.jsonc", "dry-run", "true")(); got["count"] != 3 || got["overwrite"] != false {
		t.Fatalf("got %+v", got)
	}
	if _, err := os.Stat("-new.jsonc"); err == nil {
		t.Fatal("the dry run wrote the output")
	}
	if got := create("-new.jsonc")("OS", "cpu"); got["bytes_written"] != int64(25) {
		t.Fatalf("got %+v", got)
	}
	if got := create(kept, "force", "true")(); got["count"] != 3 {
		t.Fatalf("got %+v", got)
	}
	t.Setenv("BAD", "1")
	c := call("config create", []string{kept, "os"}, "force", "true")
	c.Printer, c.JSON = testPrinter(t), true
	if got := registry(t).Decide(run(c)); got != failed(contract.Runtime) {
		t.Fatalf("truncated config: got %+v", got)
	}
	if left, err := os.ReadFile(kept); err != nil || string(left) != `{"modules":["os","cpu","colors"]}`+"\n" {
		t.Fatalf("a failed run changed the output: %q %v", left, err)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 3 {
		t.Fatalf("left files: %v", entries)
	}
}
