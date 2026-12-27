package kepubify

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLinkedGuard(t *testing.T) {
	providertest.LinkedOutput(t, Provider, "kepubify convert", "out.kepub.epub", func(t *testing.T, dir string) provider.Call {
		tool(t, "")
		return newCall(t, nil, nil, book(t, t.TempDir()+"/a.epub"), dir+"/out.kepub.epub")
	})
}
