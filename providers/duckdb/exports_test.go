package duckdb

import (
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestDamagedExports gives files that duckdb cut while it exits 0, and values that a format cannot hold.
func TestDamagedExports(t *testing.T) {
	const rows = `*'FROM "ncly rows"'*`
	on := func(pattern, script string) string { return `case "$all" in ` + pattern + `) ` + script + `;; esac` }
	for name, tc := range map[string]struct {
		format, script string
		want           contract.Verdict
	}{
		"no rows":         {"csv", on(rows, "echo '[]'; exit 0"), refusal(client.CodeNoResult)},
		"cut lines":       {"jsonlines", on("*'.mode jsonlines'*", `printf '{"a":1}\n{"a":\n'; exit 0`), broken(contract.Runtime)},
		"lost line":       {"jsonlines", on("*'.mode jsonlines'*", `printf '{"a":1}\n'; exit 0`), broken(contract.Runtime)},
		"cut html":        {"html", on("*'.mode html'*", `printf '<tr><th>a</th>\n<th>b</th>\n</tr>\n'; exit 0`), broken(contract.Runtime)},
		"tab in a value":  {"tabs", on("*'.mode tabs'*", `printf 'a\n1\t2\nx\n'; exit 0`), refusal(contract.UsageInvalid)},
		"line in a value": {"markdown", on("*'.mode markdown'*", `printf '| a |\n|---|\n| 1\n2 |\n| x |\n'; exit 0`), refusal(contract.UsageInvalid)},
		"cut export":      {"csv", on("*'.mode csv'*", `printf 'a\r\n1\r\n"x'; exit 0`), broken(contract.Runtime)},
		"lost row":        {"csv", on("*'.mode csv'*", `printf 'a\r\n1\r\n'; exit 0`), broken(contract.Runtime)},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := folder(t)
			call := find(t, "export").call(t, dir)
			call.Flags = flags{"format": tc.format}
			refuses(t, call, tc.want, dir)
		})
	}
}
