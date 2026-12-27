package opustools

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "opustools encode", "out.opus", func(t *testing.T, output, action string) provider.Call {
		fakeTools(t, action)
		return newCall(t, "encode", nil, "testdata/tone.wav", output)
	})
}
