package buku

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	single := []byte(schema + "[" + one + "]")
	providertest.DamagedFile(t, Provider, "buku tag list", single, func(t *testing.T, data []byte) providertest.FileCase {
		fakeTool(t, `case "$1" in -t) printf '1. old (1)\n'; exit;; esac`, nil)
		return bookCase(t, data, "tag list")
	})
	providertest.DamagedFile(t, Provider, "buku random", single, func(t *testing.T, data []byte) providertest.FileCase {
		fakeTool(t, "", nil)
		return bookCase(t, data, "random")
	})

	// Both commands read an existing database before changing its indexes.
	a := strings.Replace(one, `"index":1`, `"index":2`, 1)
	b := strings.Replace(two, `"index":2`, `"index":1`, 1)
	reversed := []byte(schema + "[" + b + "," + a + "]")
	ordered := "[" + one + "," + two + "]"
	providertest.DamagedFile(t, Provider, "buku swap", reversed, func(t *testing.T, data []byte) providertest.FileCase {
		fakeTool(t, "", flags{"AFTER": ordered})
		return bookCase(t, data, "swap", "1", "2")
	})
	providertest.DamagedFile(t, Provider, "buku reorder", reversed, func(t *testing.T, data []byte) providertest.FileCase {
		fakeTool(t, `case "$1 $2" in "-p --order") echo "$MATCHES"; exit;; esac`, flags{"AFTER": ordered, "MATCHES": "[" + a + "," + b + "]"})
		return bookCase(t, data, "reorder")
	})
}

func bookCase(t *testing.T, data []byte, command string, args ...string) providertest.FileCase {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "b.db", string(data))
	return providertest.FileCase{Call: request(t, dir, command, args, nil), Protected: []string{dir}}
}
