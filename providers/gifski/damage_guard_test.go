package gifski

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "gifski convert", y4m("", 17), func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		tool(t, save, moving(t, 4, 2, 0, 5, 5))
		input := put(t, dir+"/in.y4m", data)
		return providertest.FileCase{Call: call(t, "convert", nil, input, dir+"/out.gif"), Protected: []string{dir}}
	})
}
