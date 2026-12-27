package tar

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "tar list", []byte(archive(t, "alpha", file("a.txt"), file("empty"))), func(t *testing.T, data []byte) providertest.FileCase {
		folder(t)
		install(t, "")
		write(t, "a.tar", string(data))
		return providertest.FileCase{Call: callOf(t, "list a.tar"), Protected: []string{"a.tar"}}
	})
}
