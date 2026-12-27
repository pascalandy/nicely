package fastfetch

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "fastfetch render", []byte(png), func(t *testing.T, b []byte) providertest.FileCase {
		fake(t, found+`printf '\033]1337;File=x\nOS: x\n'`)
		dir := t.TempDir()
		image := write(t, dir+"/i.png", string(b))
		c := call("render", []string{"os"}, "logo", image, "logo-type", "iterm", "logo-width", "4", "logo-height", "2")
		c.Printer = testPrinter(t)
		return providertest.FileCase{Call: c, Protected: []string{dir}, AllowTrailing: "Fastfetch draws the first complete image and permits data after its end"}
	})
}
