package yq

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "yq build", "out.json", func(t *testing.T, dir string) provider.Call {
		fakeYQ(t, one, asJSON)
		return call(t, "build", []string{".", dir + "/out.json"}, nil)
	})
}
