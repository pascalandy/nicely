package video

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestExtension(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}
