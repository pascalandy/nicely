package editly

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	codes := providertest.WriterCodes{Create: contract.Runtime, Force: contract.Runtime}
	providertest.CompetingWriter(t, Provider, "editly compose", "out.mp4", func(t *testing.T, output, action string) provider.Call {
		env := setupOffline(t, strings.Replace(stubEditlyOK, "out=\"\"", action+"out=\"\"", 1), true)
		c := testCall(t, "compose", env.img)
		c.Flags["output"] = output
		return c
	}, codes)
}
