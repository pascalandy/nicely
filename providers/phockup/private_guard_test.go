package phockup

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrivateGuard(t *testing.T) {
	c, _, _ := setup(t, plan+`/bin/cp -p "$1/a" "$2/2024/a"`)
	if err := os.Chmod("-in/a", 0o644); err != nil {
		t.Fatal(err)
	}
	providertest.PrivateOutput(t, Provider, "phockup copy", c, "out")
}
