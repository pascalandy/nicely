package mkvtoolnix

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "mkvtoolnix merge", "out.mkv", func(t *testing.T, output, action string) provider.Call {
		s := tool(t, action)
		return newCall(t, "merge", nil, output, s.dir+"/a.mkv")
	})
}
