package miller

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "miller cat", "out.csv", func(t *testing.T, dir string) provider.Call {
		fake(t, table)
		return newCall(t, "cat", flags{"output": dir + "/out.csv"}, put(t, t.TempDir(), "in.csv", "a\n1\n"))
	})
}
