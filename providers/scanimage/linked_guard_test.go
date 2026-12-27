package scanimage

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "scanimage batch", "out-001.png", func(t *testing.T, dir string) provider.Call {
		tool(t, "")
		return newCall(t, "batch", flags{"count": "1"}, nil, dir+"/out.png")
	})
}
