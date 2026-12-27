package rename

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	useFake(t, "", "")
	inFolder(t, map[string]string{"a.jpeg": "content"})
	if err := os.Chmod("a.jpeg", 0o644); err != nil {
		t.Fatal(err)
	}
	providertest.PrivateOutput(t, Provider, "rename copy", newCall(t, "copy", jpg(), "a.jpeg"), "a.jpg")
}
