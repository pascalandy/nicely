package jpegoptim

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestWriterGuard(t *testing.T) {
	providertest.CompetingWriter(t, Provider, "jpegoptim optimize", "out.jpg", func(t *testing.T, output, action string) provider.Call {
		dir := place(t, "photo.jpg")
		fake(t, action+answers(t, "testdata/optimal.jpg"))
		return call(t, "optimize", nil, dir+"/photo.jpg", output)
	})
}
