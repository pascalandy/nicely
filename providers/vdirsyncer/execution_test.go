package vdirsyncer

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestSuccessDualModeAndMetadata(t *testing.T) {
	call := setup(t)
	if err := os.WriteFile("-pair/left/a.ics", []byte(sampleICS), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-pair/left/displayname", []byte("Agenda"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-pair/left/color", []byte("#ff0000"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-pair/left/description", []byte("Work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("-pair/left", "link"); err != nil {
		t.Fatal(err)
	}
	fakeSuccess(t, writeSQLiteFixture(t))

	// showconfig via symlink/.. root in both JSON and human modes.
	var human bytes.Buffer
	c := call
	c.Path = "vdirsyncer showconfig"
	c.Args = []string{"link/.."}
	c.Stdout = &human
	out := handle(t.Context(), c)
	data, _ := out.Data.(map[string]any)
	if len(out.Errors) != 0 || data["extension"] != ".ics" || data["storages"] != 2 {
		t.Fatalf("showconfig: %+v", out)
	}
	if !strings.Contains(human.String(), ".ics") || strings.HasPrefix(strings.TrimSpace(human.String()), "{") {
		t.Fatalf("showconfig human stdout = %q", human.String())
	}

	cJSON := c
	cJSON.JSON = true
	var jsonBuf bytes.Buffer
	cJSON.Stdout = &jsonBuf
	outJSON := handle(t.Context(), cJSON)
	if len(outJSON.Errors) != 0 || jsonBuf.Len() != 0 {
		t.Fatalf("showconfig json mode: out=%+v buf=%q", outJSON, jsonBuf.String())
	}
	raw, err := json.Marshal(outJSON.Data)
	if err != nil || !strings.Contains(string(raw), `".ics"`) {
		t.Fatalf("json data = %s err=%v", raw, err)
	}

	// Dry-run and real execution for discover, sync, metasync with leading-dash output (-out-*).
	for _, verb := range []string{"discover", "sync", "metasync"} {
		outDir := "-out-" + verb
		var planBuf bytes.Buffer
		planCall := call
		planCall.Path = "vdirsyncer " + verb
		planCall.Args = []string{"-pair", outDir}
		planCall.Flags = map[string]string{"dry-run": "true"}
		planCall.Stdout = &planBuf
		planOut := handle(t.Context(), planCall)
		planData, _ := planOut.Data.(map[string]any)
		if len(planOut.Errors) != 0 || planData["dry_run"] != true || planBuf.Len() == 0 || strings.HasPrefix(strings.TrimSpace(planBuf.String()), "{") {
			t.Fatalf("%s dry-run: out=%+v buf=%q", verb, planOut, planBuf.String())
		}
		if _, err := os.Stat(outDir); !os.IsNotExist(err) {
			t.Fatalf("%s dry-run created %s", verb, outDir)
		}

		var runBuf bytes.Buffer
		runCall := call
		runCall.Path = "vdirsyncer " + verb
		runCall.Args = []string{"-pair", outDir}
		runCall.Stdout = &runBuf
		runOut := handle(t.Context(), runCall)
		runData, _ := runOut.Data.(map[string]any)
		if len(runOut.Errors) != 0 || runData["collections"] != 1 || runBuf.Len() == 0 || strings.HasPrefix(strings.TrimSpace(runBuf.String()), "{") {
			t.Fatalf("%s run: out=%+v buf=%q", verb, runOut, runBuf.String())
		}
		if verb == "sync" {
			if runData["left_items"] != 1 || runData["right_items"] != 1 {
				t.Fatalf("sync counts: %+v", runData)
			}
			got, err := os.ReadFile(filepath.Join(outDir, "right/a.ics"))
			if err != nil || string(got) != sampleICS {
				t.Fatalf("synced item mismatch: %q %v", got, err)
			}
		}
		if verb == "metasync" {
			for k, want := range map[string]string{"displayname": "Agenda", "color": "#ff0000", "description": "Work"} {
				got, err := os.ReadFile(filepath.Join(outDir, "right", k))
				if err != nil || string(got) != want {
					t.Fatalf("metasync %s mismatch: %q %v", k, got, err)
				}
			}
		}
	}

	// Empty pair defaults to .ics on sync.
	if err := os.MkdirAll("empty/left", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("empty/right", 0o700); err != nil {
		t.Fatal(err)
	}
	emptyCall := call
	emptyCall.Path = "vdirsyncer sync"
	emptyCall.Args = []string{"empty", "empty-out"}
	emptyOut := handle(t.Context(), emptyCall)
	emptyData, _ := emptyOut.Data.(map[string]any)
	if len(emptyOut.Errors) != 0 || emptyData["extension"] != ".ics" {
		t.Fatalf("empty pair sync: %+v", emptyOut)
	}
}

func TestSimulatedFailuresNoPublication(t *testing.T) {
	cases := []struct {
		name string
		verb string
		args []string
		body string
	}{
		{"showconfig-truncated-json", "showconfig", []string{"-pair"}, "echo '{'"},
		{"discover-exit1", "discover", []string{"-pair", "out"}, "exit 1"},
		{"sync-exit0-stderr-error", "sync", []string{"-pair", "out"}, `
PATH=/usr/bin:/bin
cfg="$2"; shift 2
if [ "$1" = "discover" ]; then
  st=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
  mkdir -p "$st"
  printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "k"}' > "$st/demo.collections"
  exit 0
fi
echo "error: silent failure" >&2
exit 0
`},
		{"sync-exit0-truncated-sqlite", "sync", []string{"-pair", "out"}, `
PATH=/usr/bin:/bin
cfg="$2"; shift 2
st=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
mkdir -p "$st"
if [ "$1" = "discover" ]; then
  printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "k"}' > "$st/demo.collections"
  exit 0
fi
printf 'SQLite format 3\0' > "$st/demo.items"
exit 0
`},
		{"metasync-exit0-bad-metadata", "metasync", []string{"-pair", "out"}, `
PATH=/usr/bin:/bin
cfg="$2"; shift 2
st=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
mkdir -p "$st"
if [ "$1" = "discover" ]; then
  printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "k"}' > "$st/demo.collections"
  exit 0
fi
printf '{"displayname": "Mismatch"}' > "$st/demo.metadata"
exit 0
`},
		{"sync-mass-delete-runtime", "sync", []string{"-pair", "out"}, `
PATH=/usr/bin:/bin
cfg="$2"; shift 2
if [ "$1" = "discover" ]; then
  st=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
  mkdir -p "$st"
  printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "k"}' > "$st/demo.collections"
  exit 0
fi
echo 'error: demo: Storage "left" was completely emptied.' >&2
exit 1
`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := setup(t)
			call.Path = "vdirsyncer " + tc.verb
			call.Args = tc.args
			fake(t, tc.body)
			out := handle(t.Context(), call)
			if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
				t.Fatalf("%s: got %+v, want RUNTIME", tc.name, out)
			}
			if _, err := os.Stat("out"); !os.IsNotExist(err) {
				t.Fatalf("%s: published failed output", tc.name)
			}
		})
	}
}

func TestUmask077(t *testing.T) {
	call := setup(t)
	if err := os.Chmod("-pair", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"left", "right"} {
		if err := os.Chmod(filepath.Join("-pair", side), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("-pair/left/a.ics", []byte(sampleICS), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("-pair/left/a.ics", 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-pair/left/displayname", []byte("Agenda"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("-pair/left/displayname", 0o644); err != nil {
		t.Fatal(err)
	}

	fakeSuccess(t, writeSQLiteFixture(t))

	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	for _, verb := range []string{"discover", "sync", "metasync"} {
		outDir := "umask-" + verb
		c := call
		c.Path = "vdirsyncer " + verb
		c.Args = []string{"-pair", outDir}
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatalf("%s failed under umask 077: %+v", verb, out)
		}
		err := filepath.WalkDir(outDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if perm := info.Mode().Perm(); perm&0o077 != 0 {
				t.Errorf("%s: %s has mode %04o (leaks group/other bits under umask 077)", verb, path, perm)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
