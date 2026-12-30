package dateutils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func guardCall(t *testing.T, command string, args []string, flags map[string]string) provider.Call {
	t.Helper()
	return provider.Call{Path: command, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)}
}

func writeBytes(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "dateutils add", []byte("2026-02-28\n"), func(t *testing.T, b []byte) providertest.FileCase {
		dir := t.TempDir()
		out := writeBytes(t, t.TempDir(), "out", b)
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+out+`'`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add", []string{"2026-01-31", "1mo"}, nil),
			Protected: []string{dir},
		}
	})
	providertest.DamagedFile(t, Provider, "dateutils add-list", []byte("2026-01-31"), func(t *testing.T, b []byte) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "dates.txt", b)
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-28`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-list", []string{path, "1mo"}, nil),
			Protected: []string{dir},
		}
	})
	providertest.DamagedFile(t, Provider, "dateutils add-durations", []byte("  1mo"), func(t *testing.T, b []byte) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "durations.txt", b)
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-28`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-durations", []string{"2026-01-31", path}, nil),
			Protected: []string{dir},
		}
	})
	providertest.DamagedFile(t, Provider, "dateutils add-text", []byte("2026-02-28\n"), func(t *testing.T, b []byte) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "notes.txt", []byte("Due 2026-01-31.\n"))
		out := writeBytes(t, t.TempDir(), "out", b)
		fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r l; do echo "${l%$(printf '\001')}"; done; exit 0; }; /bin/cat '`+out+`'`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-text", []string{path, "1mo"}, nil),
			Protected: []string{dir},
		}
	})
}
