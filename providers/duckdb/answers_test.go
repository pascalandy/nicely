package duckdb

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestNotFinite gives a value that no JSON file can hold. A query shows it as text.
func TestNotFinite(t *testing.T) {
	tool(t, `case "$all" in *'FROM "ncly rows"'* | *'SELECT a'*) echo '[{"a":[NaN,-Infinity]}]'; exit 0;; esac`)
	dir := folder(t)
	v, data := run(t, find(t, "query").call(t, dir))
	if raw, _ := json.Marshal(data["rows"]); v.Exit != 0 || string(raw) != `[{"a":["NaN","-Infinity"]}]` {
		t.Errorf("%+v %s", v, raw)
	}
	call := find(t, "export").call(t, dir)
	call.Flags = flags{"format": "jsonlines"}
	refuses(t, call, refusal(contract.UsageInvalid), dir)
}

func TestLongAnswer(t *testing.T) {
	dir := folder(t)
	tool(t, `printf '[{"a":"'; /usr/bin/head -c 8000001 /dev/zero | /usr/bin/tr '\0' x; printf '"}]'; exit 0`)
	refuses(t, find(t, "query").call(t, dir), broken(contract.Runtime), dir)
}

// TestImportRace lets another program make the missing database during the import, which has no --force.
func TestImportRace(t *testing.T) {
	dir := folder(t)
	tool(t, `[ -e x ] || echo other > x`)
	if v, _ := run(t, find(t, "import").call(t, dir)); v != broken(client.CodeOutputConflict) {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile("x"); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
}
