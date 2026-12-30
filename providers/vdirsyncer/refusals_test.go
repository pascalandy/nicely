package vdirsyncer

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsInvalidPairAndOutput(t *testing.T) {
	base := setup(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	fake(t, "exit 1")

	if err := os.Symlink("-pair/left", "link-left"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", "dangling"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("taken", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, badOut := range []string{"-pair", "taken", "out/", "-pair/sub", "link-left/../sub", "missing/../sub", "dangling"} {
		for _, verb := range []string{"discover", "sync", "metasync"} {
			call := base
			call.Path = "vdirsyncer " + verb
			call.Args = []string{"-pair", badOut}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "VDIRSYNCER_OUTPUT_UNAVAILABLE", Exit: contract.ExitUsage}, ".")
		}
	}

	badInputs := []struct {
		name string
		prep func(t *testing.T) string
	}{
		{"truncated-ics", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "left/a.ics"), []byte("BEGIN:VCALENDAR"), 0o600)
			return d
		}},
		{"unbalanced-ics", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "left/a.ics"), []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:1\nEND:VCALENDAR\n"), 0o600)
			return d
		}},
		{"truncated-vcf", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "left/a.vcf"), []byte("BEGIN:VCARD"), 0o600)
			return d
		}},
		{"corrupt-status-metadata", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.metadata"), []byte("{bad"), 0o600)
			return d
		}},
		{"status-metadata-null-value", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.metadata"), []byte(`{"displayname":null}`), 0o600)
			return d
		}},
		{"status-metadata-invalid-utf8", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.metadata"), []byte("{\"displayname\":\"\xff\"}"), 0o600)
			return d
		}},
		{"status-metadata-non-string", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.metadata"), []byte(`{"displayname":123}`), 0o600)
			return d
		}},
		{"corrupt-status-items", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.items"), []byte("not sqlite"), 0o600)
			return d
		}},
		{"zero-filled-status-items", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			buf := make([]byte, 4096)
			copy(buf, "SQLite format 3\x00")
			binary.BigEndian.PutUint16(buf[16:18], 4096)
			_ = os.WriteFile(filepath.Join(d, "status/demo.items"), buf, 0o600)
			return d
		}},
		{"corrupt-status-collections", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.collections"), []byte("{bad"), 0o600)
			return d
		}},
		{"status-collections-invalid-utf8", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "p")
			_ = os.MkdirAll(filepath.Join(d, "left"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "right"), 0o700)
			_ = os.MkdirAll(filepath.Join(d, "status"), 0o700)
			_ = os.WriteFile(filepath.Join(d, "status/demo.collections"), []byte("{\"collections\":[[null,[{\"collection\":null},{\"collection\":null}]]],\"cache_key\":\"\xff\"}"), 0o600)
			return d
		}},
		{"missing-parent-dotdot", func(t *testing.T) string { return "missing/../-pair" }},
	}

	for _, tc := range badInputs {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.prep(t)
			call := base
			call.Path = "vdirsyncer showconfig"
			call.Args = []string{in}
			assertRefusal(t, reg, call, contract.Verdict{Lead: "VDIRSYNCER_INVALID_PAIR", Exit: contract.ExitUsage})
			for _, verb := range []string{"discover", "sync", "metasync"} {
				c := base
				c.Path = "vdirsyncer " + verb
				c.Args = []string{in, "out"}
				providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "VDIRSYNCER_INVALID_PAIR", Exit: contract.ExitUsage}, ".")
			}
		})
	}
}

func TestConflictRefusals(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	cases := []struct {
		name   string
		verb   string
		stderr string
	}{
		{"sync-item-conflict", "sync", `error: demo: One item changed on both sides. Resolve this conflict manually.`},
		{"sync-ident-conflict", "sync", `error: demo: Storage "left" contains multiple items with the same UID or even content.`},
		{"metasync-displayname-conflict", "metasync", `error: Unknown error occurred for demo: displayname`},
		{"metasync-color-conflict", "metasync", `error: Unknown error occurred for demo: color`},
		{"metasync-description-conflict", "metasync", `error: Unknown error occurred for demo: description`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := setup(t)
			call.Path = "vdirsyncer " + tc.verb
			call.Args = []string{"-pair", "out"}
			fake(t, `
PATH=/usr/bin:/bin
cfg="$2"; shift 2
if [ "$1" = "discover" ]; then
  st=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
  mkdir -p "$st"
  printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "k"}' > "$st/demo.collections"
  exit 0
fi
printf '%s\n' '`+tc.stderr+`' >&2
exit 1
`)
			planCall := call
			planCall.Flags = map[string]string{"dry-run": "true"}
			if planOut := handle(t.Context(), planCall); len(planOut.Errors) != 0 {
				t.Fatalf("dry-run failed unexpectedly: %+v", planOut)
			}
			assertRefusal(t, reg, call, contract.Verdict{Lead: "VDIRSYNCER_CONFLICT", Exit: contract.ExitUsage})
			if _, err := os.Stat("out"); !os.IsNotExist(err) {
				t.Fatal("published output on conflict")
			}
		})
	}
}
