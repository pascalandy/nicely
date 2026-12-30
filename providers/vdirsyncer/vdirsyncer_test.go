package vdirsyncer

import (
	"bytes"
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const sampleICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Nicely//Test//EN\r\nBEGIN:VEVENT\r\nUID:a\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260201T100000Z\r\nSUMMARY:Local\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func setup(t *testing.T) provider.Call {
	t.Helper()
	dir := t.TempDir()
	for _, side := range []string{"left", "right"} {
		if err := os.MkdirAll(filepath.Join(dir, "-pair", side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return provider.Call{Printer: bundle.Printer("en"), Path: "vdirsyncer sync", Args: []string{"-pair", "out"}}
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n" +
		`if [ "$1" = "--version" ]; then echo "vdirsyncer, version 0.21.0"; exit 0; fi` + "\n" +
		body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "vdirsyncer"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func fakeSuccess(t *testing.T, sqliteFixture string) {
	t.Helper()
	body := `
PATH=/usr/bin:/bin
cfg=""
if [ "$1" = "-c" ]; then
  cfg="$2"
  shift 2
fi
cmd="$1"
status_path=$(sed -n 's/^status_path = "\(.*\)"$/\1/p' "$cfg")
left_path=$(sed -n '/^\[storage left\]/,/^\[/s/^path = "\(.*\)"$/\1/p' "$cfg")
right_path=$(sed -n '/^\[storage right\]/,/^\[/s/^path = "\(.*\)"$/\1/p' "$cfg")
fileext=$(sed -n '/^\[storage left\]/,/^\[/s/^fileext = "\(.*\)"$/\1/p' "$cfg")

case "$cmd" in
  showconfig)
    printf '{"storages":[{"instance_name":"left","type":"filesystem","path":"%s","fileext":"%s"},{"instance_name":"right","type":"filesystem","path":"%s","fileext":"%s"}]}\n' "$left_path" "$fileext" "$right_path" "$fileext"
    exit 0
    ;;
  discover)
    mkdir -p "$status_path"
    printf '{"collections": [[null, [{"collection": null}, {"collection": null}]]], "cache_key": "fakekey"}' > "$status_path/demo.collections"
    exit 0
    ;;
  sync)
    for f in "$left_path"*"$fileext"; do
      [ -f "$f" ] && cp "$f" "$right_path"
    done
    for f in "$right_path"*"$fileext"; do
      [ -f "$f" ] && cp "$f" "$left_path"
    done
    cp "` + sqliteFixture + `" "$status_path/demo.items"
    exit 0
    ;;
  metasync)
    meta="{"
    sep=""
    for key in displayname color description; do
      if [ -f "$left_path$key" ] && [ ! -f "$right_path$key" ]; then
        cp "$left_path$key" "$right_path$key"
      elif [ -f "$right_path$key" ] && [ ! -f "$left_path$key" ]; then
        cp "$right_path$key" "$left_path$key"
      fi
      if [ -f "$left_path$key" ]; then
        val=$(tr -d '\r\n' < "$left_path$key")
        meta="$meta$sep\"$key\": \"$val\""
        sep=", "
      fi
    done
    meta="$meta}"
    printf '%s' "$meta" > "$status_path/demo.metadata"
    exit 0
    ;;
esac
exit 1
`
	fake(t, body)
}

func writeSQLiteFixture(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 4096)
	copy(buf, "SQLite format 3\x00")
	binary.BigEndian.PutUint16(buf[16:18], 4096)
	buf[18] = 1
	buf[19] = 1
	buf[21] = 64
	buf[22] = 32
	buf[23] = 32
	binary.BigEndian.PutUint32(buf[28:32], 1)
	binary.BigEndian.PutUint32(buf[56:60], 1)
	path := filepath.Join(t.TempDir(), "valid.items")
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertRefusal(t *testing.T, reg contract.Registry, call provider.Call, want contract.Verdict) {
	t.Helper()
	for _, jsonMode := range []bool{true, false} {
		c := call
		c.JSON = jsonMode
		var buf bytes.Buffer
		c.Stdout = &buf
		out := handle(t.Context(), c)
		got := reg.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} }).Verdict
		if got != want {
			t.Fatalf("%s (json=%v): got verdict %+v, want %+v (errors=%+v)", c.Path, jsonMode, got, want, out.Errors)
		}
		if buf.Len() != 0 {
			t.Fatalf("%s (json=%v): unexpected stdout %q on refusal", c.Path, jsonMode, buf.String())
		}
	}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrereqMissingAllCommands(t *testing.T) {
	base := setup(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	t.Setenv("PATH", t.TempDir())

	t.Run("showconfig", func(t *testing.T) {
		call := base
		call.Path = "vdirsyncer showconfig"
		call.Args = []string{"-pair"}
		assertRefusal(t, reg, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	})

	for _, verb := range []string{"discover", "sync", "metasync"} {
		t.Run(verb, func(t *testing.T) {
			call := base
			call.Path = "vdirsyncer " + verb
			call.Args = []string{"-pair", "out"}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, ".")
			assertRefusal(t, reg, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
		})
	}
}

func TestUsageInvalid(t *testing.T) {
	base := setup(t)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	fake(t, "exit 1")

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"showconfig-0", nil},
		{"showconfig-extra", []string{"-pair", "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := base
			call.Path = "vdirsyncer showconfig"
			call.Args = tc.args
			assertRefusal(t, reg, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage})
		})
	}

	for _, tc := range []struct {
		name string
		path string
		args []string
	}{
		{"discover-1", "vdirsyncer discover", []string{"-pair"}},
		{"discover-extra", "vdirsyncer discover", []string{"-pair", "out", "extra"}},
		{"sync-1", "vdirsyncer sync", []string{"-pair"}},
		{"sync-extra", "vdirsyncer sync", []string{"-pair", "out", "extra"}},
		{"metasync-1", "vdirsyncer metasync", []string{"-pair"}},
		{"metasync-extra", "vdirsyncer metasync", []string{"-pair", "out", "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := base
			call.Path = tc.path
			call.Args = tc.args
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, ".")
		})
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := setup(t)
			marker := filepath.Join(t.TempDir(), "started")
			fake(t, ": > "+marker+"\nexec /bin/sleep 10")
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{
				Marker: marker,
				Signal: tc.signal,
				Want:   tc.want,
				Paths:  []string{"."},
			}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
		})
	}
}
