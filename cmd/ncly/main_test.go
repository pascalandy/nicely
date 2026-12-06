package main

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

// TestEveryBundledProviderMatchesItsManifest catches a broken bundled
// provider before a release ships it.
func TestEveryBundledProviderMatchesItsManifest(t *testing.T) {
	for _, e := range bundled {
		if err := provider.Check(e); err != nil {
			t.Error(err)
		}
	}
}
