package tar

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "tar create", "out.tar", func(t *testing.T, output, action string) provider.Call {
		folder(t)
		install(t, action)
		result(t, archive(t, "alpha", file("a.txt")))
		c := callOf(t, "create out.tar a.txt")
		c.Args[0] = output
		return c
	})
}
