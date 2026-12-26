package glances

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadTakesTheSecondRefresh(t *testing.T) {
	fake(t, prints(`{"cpu": {"total": null}}`+"\n"+`{"cpu": {"total": 1.50, "user": "a\u001b"}, "raid": [], "fs": [{"free": 7}], "_errors": [{"plugin": "gpu"}]}`))
	got, text := run(t, newCall(t, "read", []string{"cpu", "raid", "fs", "gpu", "cpu"}))
	if got["plugin_count"] != 4 || got["without_data_count"] != 1 || got["complete"] != false || !slices.Equal(got["failed"].([]string), []string{"gpu"}) {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"cpu.total  1.50\n", "fs  {\"free\": 7}\n", "No data on this machine: raid.", "could not read: gpu."} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
	if strings.Contains(text, "\x1b") {
		t.Errorf("a control character in %q", text)
	}
}

func TestSampleKeepsTheText(t *testing.T) {
	fake(t, prints(`"fs./a,b.free",cpu.total`+"\n7,1.0\nN/A,2.0"))
	got, text := run(t, newCall(t, "sample", []string{"fs.free", "raid", "cpu.total"}, "samples", "2"))
	rows := got["rows"].([][]string)
	if got["column_count"] != 2 || got["row_count"] != 2 || rows[1][0] != "N/A" || rows[1][1] != "2.0" || got["without_data_count"] != 1 {
		t.Fatalf("got %+v", got)
	}
	if !strings.HasPrefix(text, "fs./a,b.free  cpu.total\n7  1.0\n") || !strings.Contains(text, "No data on this machine: raid.") {
		t.Fatalf("text %q", text)
	}
}

func TestModulesTellTheCommands(t *testing.T) {
	fake(t, prints("Plugins list: cpu, ports, processlist\nExporters list: csv, json"))
	got, text := run(t, newCall(t, "modules", nil))
	if got["plugin_count"] != 3 || got["exporter_count"] != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"cpu  read, sample, export-csv, export-json\n", "ports  -\n", "processlist  read, export-json\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %q", want, text)
		}
	}
}

// TestCallerSettingsNeverReachGlances reads the words and the environment that glances receives.
func TestCallerSettingsNeverReachGlances(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	t.Setenv("GLANCES_IP__PUBLIC_API", "https://example.com")
	t.Setenv("DOCKER_HOST", "tcp://example.com")
	t.Setenv("LOG_CFG", "/nope")
	fake(t, `[ -f "$conf" ] && [ ! -s "$conf" ] && [ -d "$XDG_CACHE_HOME" ] || exit 9
printf '%s|' "$@" "$GLANCES_IP__PUBLIC_API$DOCKER_HOST$LOG_CFG" > "`+seen+`"
`+prints("{}\n"+`{"processlist": [{"pid": 1}]}`))
	run(t, newCall(t, "read", []string{"processlist"}, "interval", "3"))
	got, err := os.ReadFile(seen)
	want := "|--stdout-json|processlist|--disable-plugin|all|--enable-plugin|processlist|--time|3|--stop-after|2|--export-process-filter|.*||"
	if err != nil || !strings.HasSuffix(string(got), want) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestTemplateNeverBecomesAnOption(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, `echo "$last" > "`+seen+`"; echo done`)
	t.Chdir(t.TempDir())
	write(t, "-t.tpl", "x")
	got, text := run(t, newCall(t, "summary", nil, "template", "-t.tpl"))
	if words, err := os.ReadFile(seen); err != nil || string(words) != "./-t.tpl\n" {
		t.Fatalf("got %q, %v", words, err)
	}
	if got["line_count"] != 1 || got["default_template"] != false || text != "done\n" {
		t.Fatalf("got %+v, %q", got, text)
	}
}
