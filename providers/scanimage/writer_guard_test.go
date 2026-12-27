package scanimage

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "scanimage scan", "out.png", func(t *testing.T, output, action string) provider.Call {
		tool(t, `if [ "$mode" = scan ]; then `+action+"fi")
		return newCall(t, "scan", nil, nil, output)
	})
}
