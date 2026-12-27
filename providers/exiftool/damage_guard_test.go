package exiftool

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDamageGuard(t *testing.T) {
	providertest.DamagedFile(t, Provider, "exiftool read", []byte(`[{"SourceFile":"photo.jpg","IFD0:Artist":"Ada"}]`), func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		installFake(t, "printf '%s' '"+string(data)+"'")
		c := provider.Call{Path: "exiftool read", Args: []string{write(t, dir+"/photo.jpg", "photo")}, Printer: testPrinter(t)}
		return providertest.FileCase{Call: c, Protected: []string{dir}}
	})
}
