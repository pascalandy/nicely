package dateutils

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func writeLines(t *testing.T, items []string) string {
	t.Helper()
	var body string
	if len(items) > 0 {
		body = strings.Join(items, "\n") + "\n"
	}
	return writeBytes(t, t.TempDir(), "results", []byte(body))
}

func TestResultsGuard(t *testing.T) {
	providertest.RequiresAll(t, Provider, "dateutils add-list", []string{"2026-02-28", "2026-03-27"}, func(t *testing.T, items []string) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "dates.txt", []byte("2026-01-31\n2026-02-27\n"))
		out := writeLines(t, items)
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+out+`'`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-list", []string{path, "1mo"}, nil),
			Protected: []string{dir},
		}
	})
	providertest.RequiresAll(t, Provider, "dateutils add-durations", []string{"2026-02-01", "2026-02-28"}, func(t *testing.T, items []string) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "durations.txt", []byte("1d\n1mo\n"))
		out := writeLines(t, items)
		fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+out+`'`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-durations", []string{"2026-01-31", path}, nil),
			Protected: []string{dir},
		}
	})
	providertest.RequiresAll(t, Provider, "dateutils add-text", []string{"2026-02-28", "2026-03-27"}, func(t *testing.T, items []string) providertest.FileCase {
		dir := t.TempDir()
		path := writeBytes(t, dir, "notes.txt", []byte("From 2026-01-31 to 2026-02-27.\n"))
		out := writeLines(t, items)
		fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r l; do echo "${l%$(printf '\001')}"; done; exit 0; }; /bin/cat '`+out+`'`)
		return providertest.FileCase{
			Call:      guardCall(t, "dateutils add-text", []string{path, "1mo"}, nil),
			Protected: []string{dir},
		}
	})
}
