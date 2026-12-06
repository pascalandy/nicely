package transcript

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestTheProviderMatchesItsManifest(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}
