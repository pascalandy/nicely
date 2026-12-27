package sqlite

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "sqlite query", []byte(`[{"a":1}]`), func(t *testing.T, data []byte) providertest.FileCase {
		tool(t, "printf '%s' '"+string(data)+"'; exit 0")
		dir := folder(t)
		return providertest.FileCase{Call: find(t, "query").call(t, dir), Protected: []string{dir}, AllowEmpty: "SQLite emits no JSON when the result has zero rows"}
	})
}
